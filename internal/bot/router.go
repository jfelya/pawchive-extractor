package bot

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"pawchive-extractor/internal/core"
	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/queue"
)

// Engine is the slice of core the bot uses.
type Engine interface {
	Config() core.Config
	LoadConfig() error
	CreatorName(ctx context.Context, service, user string) string
	CreatorTotal(ctx context.Context, service, user string) int
	TopCreators(ctx context.Context, n int) ([]core.CreatorHit, error)
	FindCreators(ctx context.Context, q string, limit int) ([]core.CreatorHit, error)
	ListPosts(ctx context.Context, service, user string, offset int, query string) ([]pawchive.PostSummary, error)
	SearchPosts(ctx context.Context, q string, offset int) ([]pawchive.PostSummary, error)
	GetPost(ctx context.Context, service, user, id string) (*pawchive.Post, error)
	DownloadPost(ctx context.Context, req core.Request) ([]core.FileResult, error)
}

// Snapshot describes what the worker is doing right now.
type Snapshot struct {
	Running    bool
	Paused     bool
	Creator    string
	Post       string
	PostsDone  int
	PostsTotal int
	File       string
	FilesDone  int
	FilesTotal int
	Percent    int
	Failures   int
}

// Reply is one message the bot should deliver.
type Reply struct {
	ChatID     int64
	Text       string
	Keyboard   *Keyboard
	Edit       int    // message id to edit instead of sending
	Answer     string // callback toast
	CallbackID string // set when the reply answers a button press

	Photo       string                      // send as a photo with Text as caption
	CaptionEdit int                         // photo message id whose caption to edit
	Delete      int                         // message id to delete first
	Album       []string                    // photo URLs to send as one album
	Track       func(msgID int, photo bool) // remembers the sent message
}

type pendingCreator struct {
	Service string
	User    string
	Creator string
	Total   int
}

// Router turns Telegram updates into queue actions and replies.
type Router struct {
	Cfg     Config
	Q       *queue.Queue
	E       Engine
	Status  func() Snapshot
	Detail  func() string
	Mute    func(time.Duration)
	SaveCfg func(Config) error
	Log     *Logger

	mu       sync.Mutex
	pending  map[string]pendingCreator
	sessions map[int64]*browseSession
	topMsg   map[int64]int
}

var idRe = regexp.MustCompile(`^[0-9]+$`)

// NewRouter builds a router with the given dependencies.
func NewRouter(cfg Config, q *queue.Queue, e Engine) *Router {
	return &Router{
		Cfg: cfg, Q: q, E: e,
		pending:  map[string]pendingCreator{},
		sessions: map[int64]*browseSession{},
		topMsg:   map[int64]int{},
	}
}

// ChatID returns the paired chat (0 until paired). Safe from other goroutines.
func (r *Router) ChatID() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Cfg.ChatID
}

// Handle processes one update.
func (r *Router) Handle(ctx context.Context, u Update) []Reply {
	if u.Callback != nil {
		return r.handleCallback(ctx, u.Callback)
	}
	if u.Message == nil {
		return nil
	}
	msg := u.Message
	chat := msg.Chat.ID
	var user int64
	if msg.From != nil {
		user = msg.From.ID
	}
	text := strings.TrimSpace(msg.Text)

	if r.Cfg.ChatID == 0 {
		return r.pair(chat, user, text)
	}
	if chat != r.Cfg.ChatID || (r.Cfg.UserID != 0 && user != r.Cfg.UserID) {
		if r.Log != nil {
			r.Log.Printf("ignored message from chat %d user %d", chat, user)
		}
		return nil
	}
	return r.command(ctx, chat, text)
}

func (r *Router) pair(chat, user int64, text string) []Reply {
	code := strings.TrimSpace(r.Cfg.PairingCode)

	// Bootstrap: while unpaired, the first /start claims the bot for that chat.
	// The pairing code still works, and any other chat is ignored afterwards.
	// This exists because Telegram's START button sends a bare /start.
	isStart := false
	if f := strings.Fields(text); len(f) > 0 {
		cmd := strings.ToLower(strings.TrimPrefix(f[0], "/"))
		if i := strings.Index(cmd, "@"); i >= 0 {
			cmd = cmd[:i]
		}
		isStart = cmd == "start"
	}
	matched := code != "" && strings.Contains(strings.ToUpper(text), strings.ToUpper(code))
	if matched || isStart {
		r.mu.Lock()
		r.Cfg.ChatID = chat
		r.Cfg.UserID = user
		r.Cfg.PairingCode = ""
		cfg := r.Cfg
		r.mu.Unlock()
		if r.SaveCfg != nil {
			if err := r.SaveCfg(cfg); err != nil && r.Log != nil {
				r.Log.Printf("pairing save failed: %v", err)
			}
		}
		if r.Log != nil {
			r.Log.Printf("paired chat %d", chat)
		}
		return []Reply{{ChatID: chat, Text: "✅ Chat autorizado. Envíame un enlace o /ayuda."}}
	}
	if r.Log != nil {
		r.Log.Printf("pairing attempt from chat %d: %q", chat, truncate(text, 60))
	}
	if len(strings.Fields(text)) == 1 && strings.HasPrefix(strings.ToLower(text), "/start") {
		return []Reply{{ChatID: chat, Text: "🔒 Falta el código.\nEnvía: /start TUCÓDIGO (con espacio)."}}
	}
	return []Reply{{ChatID: chat, Text: "🔒 No autorizado.\nEnvía /start seguido del código, separado por un espacio."}}
}

func (r *Router) command(ctx context.Context, chat int64, text string) []Reply {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return r.reply(chat, "Envíame un enlace o /ayuda.")
	}
	cmd := strings.ToLower(fields[0])
	if strings.HasPrefix(cmd, "/") {
		cmd = strings.TrimPrefix(cmd, "/")
		if i := strings.Index(cmd, "@"); i >= 0 {
			cmd = cmd[:i]
		}
		rest := strings.Join(fields[1:], " ")
		if rr := r.runCommand(ctx, chat, cmd, rest); rr != nil {
			return rr
		}
		if strings.HasPrefix(text, "/") {
			return r.reply(chat, "No conozco ese comando. Prueba /ayuda.")
		}
	}
	return r.link(ctx, chat, text)
}

func (r *Router) runCommand(ctx context.Context, chat int64, cmd, rest string) []Reply {
	switch cmd {
	case "start", "ayuda", "help":
		return r.reply(chat, helpText)
	case "ver", "browse":
		return r.view(ctx, chat, rest)
	case "artistas", "artists", "top":
		return r.artists(ctx, chat)
	case "artista", "artist", "quien":
		return r.artistSearch(ctx, chat, rest)
	case "buscar", "search":
		return r.search(ctx, chat, rest)
	case "estado", "status":
		if r.Status == nil {
			return r.reply(chat, "Sin información de estado.")
		}
		host, _ := os.Hostname()
		return r.reply(chat, StatusText(r.Status(), host, r.Q.Queued()))
	case "cola", "queue":
		return r.reply(chat, r.queueText())
	case "pausa", "pause":
		_ = r.Q.Pause(true)
		return r.reply(chat, "⏸ En pausa. Termino el post actual y no tomo más trabajo.")
	case "reanudar", "resume":
		_ = r.Q.Pause(false)
		return r.reply(chat, "▶ Reanudado.")
	case "cancelar", "cancel":
		if rest == "" {
			return r.reply(chat, "Uso: /cancelar <id>  (el id sale en /cola)")
		}
		ok, _ := r.Q.Cancel(rest)
		if !ok {
			return r.reply(chat, "No puedo cancelar ese id: no existe o ya está en curso.")
		}
		return r.reply(chat, "🗑 "+rest+" fuera de la cola. No se borró ningún archivo.")
	case "detalle", "detail":
		if r.Detail == nil || r.Detail() == "" {
			return r.reply(chat, "Todavía no hay un lote terminado.")
		}
		return r.reply(chat, r.Detail())
	case "silenciar", "mute":
		d := parseDuration(rest)
		if d <= 0 {
			return r.reply(chat, "Uso: /silenciar 30m | 1h | 2h")
		}
		if r.Mute != nil {
			r.Mute(d)
		}
		return r.reply(chat, "🔇 Avisos silenciados hasta "+time.Now().Add(d).Format("15:04")+".")
	case "id":
		return r.reply(chat, fmt.Sprintf("Chat: %d\nUsuario: %d", r.Cfg.ChatID, r.Cfg.UserID))
	}
	return nil
}

func (r *Router) link(ctx context.Context, chat int64, text string) []Reply {
	p := core.ParseInput(text)
	switch p["kind"] {
	case "post":
		if !r.validTarget(p["service"], p["user"], p["post"]) {
			return r.reply(chat, "Ese enlace de post no parece válido.")
		}
		if r.Q.Pending() >= r.Cfg.MaxQueue {
			return r.reply(chat, "La cola está llena. Espera a que termine algo o usa /cola.")
		}
		creator := r.E.CreatorName(ctx, p["service"], p["user"])
		if creator == "" {
			creator = p["user"]
		}
		_, err := r.Q.Add([]queue.Job{{
			Kind: queue.KindPost, Service: p["service"], User: p["user"],
			Creator: creator, PostID: p["post"],
		}})
		if err != nil {
			return r.reply(chat, "No pude encolar el post: "+err.Error())
		}
		return r.reply(chat, fmt.Sprintf("📥 Encolado: %s · post %s\nEn cola: %d", creator, p["post"], r.Q.Queued()))
	case "creator":
		if !r.validTarget(p["service"], p["user"], "") {
			return r.reply(chat, "Ese enlace de creador no parece válido.")
		}
		total := r.E.CreatorTotal(ctx, p["service"], p["user"])
		creator := r.E.CreatorName(ctx, p["service"], p["user"])
		if creator == "" {
			creator = p["user"]
		}
		if total > 0 && r.Q.Pending()+total > r.Cfg.MaxQueue {
			return r.reply(chat, fmt.Sprintf("Son %d posts y la cola admite %d. Baja el número o espera.", total, r.Cfg.MaxQueue))
		}
		r.mu.Lock()
		if len(r.pending) > 50 {
			r.pending = map[string]pendingCreator{}
		}
		code := NewPairingCode()[:4]
		r.pending[code] = pendingCreator{Service: p["service"], User: p["user"], Creator: creator, Total: total}
		r.mu.Unlock()

		label := fmt.Sprintf("¿Encolar los %d posts de %s?", total, creator)
		if total == 0 {
			label = fmt.Sprintf("¿Encolar todos los posts de %s? (no pude leer el total)", creator)
		}
		return []Reply{{
			ChatID: chat,
			Text:   label,
			Keyboard: &Keyboard{Rows: [][]Button{
				{{Text: "⬇️ Descargar todo", Data: "cc:" + code}},
				{{Text: "🖼 Ver posts", Data: "vc:" + code}, {Text: "Cancelar", Data: "cn:" + code}},
			}},
		}}
	}
	return r.artistSearch(ctx, chat, text)
}

func (r *Router) handleCallback(ctx context.Context, cb *CallbackQuery) []Reply {
	if r.Cfg.ChatID == 0 || cb.From.ID != r.Cfg.UserID {
		return nil
	}
	parts := strings.SplitN(cb.Data, ":", 2)
	if len(parts) == 2 {
		switch parts[0] {
		case "cc", "cn", "vc":
			r.mu.Lock()
			pc, ok := r.pending[parts[1]]
			if ok {
				delete(r.pending, parts[1])
			}
			r.mu.Unlock()
			if !ok {
				return []Reply{{ChatID: r.Cfg.ChatID, Answer: "Ese botón ya no vale; vuelve a enviar el enlace.", CallbackID: cb.ID}}
			}
			switch parts[0] {
			case "cn":
				return []Reply{{ChatID: r.Cfg.ChatID, Text: "Ok, no encolo nada.", Answer: "Cancelado", CallbackID: cb.ID}}
			case "vc":
				out := r.startCreator(ctx, r.Cfg.ChatID, pc.Service, pc.User)
				for i := range out {
					out[i].CallbackID = cb.ID
				}
				return out
			default:
				_, err := r.Q.Add([]queue.Job{{
					Kind: queue.KindCreator, Service: pc.Service, User: pc.User, Creator: pc.Creator,
				}})
				if err != nil {
					return []Reply{{ChatID: r.Cfg.ChatID, Text: "No pude encolar: " + err.Error(), Answer: "Error", CallbackID: cb.ID}}
				}
				return []Reply{{
					ChatID:     r.Cfg.ChatID,
					Text:       fmt.Sprintf("📥 Encolado %s. Busco la lista de posts y empiezo.", pc.Creator),
					Answer:     "Encolado",
					CallbackID: cb.ID,
				}}
			}
		}
	}
	return r.browseCallback(ctx, cb)
}

func (r *Router) queueText() string {
	jobs := r.Q.All()
	if len(jobs) == 0 {
		return "La cola está vacía."
	}
	var b strings.Builder
	shown := 0
	for _, j := range jobs {
		if j.Status != queue.StatusQueued && j.Status != queue.StatusRunning {
			continue
		}
		if shown == 10 {
			b.WriteString("…\n")
			break
		}
		mark := "•"
		if j.Status == queue.StatusRunning {
			mark = "▶"
		}
		label := j.Title
		if label == "" {
			if j.PostID != "" {
				label = "post " + j.PostID
			} else {
				label = "lote de creador"
			}
		}
		fmt.Fprintf(&b, "%s %s %s — %s\n", mark, j.ID, j.Creator, label)
		shown++
	}
	if shown == 0 {
		return "La cola está vacía."
	}
	fmt.Fprintf(&b, "En cola: %d", r.Q.Queued())
	return strings.TrimRight(b.String(), "\n")
}

func (r *Router) reply(chat int64, text string) []Reply {
	return []Reply{{ChatID: chat, Text: text}}
}

func (r *Router) validTarget(service, user, post string) bool {
	if !core.ValidService(service) || !idRe.MatchString(user) {
		return false
	}
	if post != "" && !idRe.MatchString(post) {
		return false
	}
	return true
}

func parseDuration(s string) time.Duration {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0
	}
	unit := time.Minute
	switch s[len(s)-1] {
	case 'h':
		unit = time.Hour
		s = s[:len(s)-1]
	case 'm':
		s = s[:len(s)-1]
	case 'd':
		unit = 24 * time.Hour
		s = s[:len(s)-1]
	}
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil || n <= 0 {
		return 0
	}
	d := time.Duration(n) * unit
	if d > 24*time.Hour {
		d = 24 * time.Hour
	}
	return d
}
