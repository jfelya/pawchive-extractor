// Command bot is the Telegram frontend for Pawchive Extractor. It runs on the
// same PC as the desktop app and shares its engine, index and download folder.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"pawchive-extractor/internal/bot"
	"pawchive-extractor/internal/core"
	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/queue"
)

const version = "0.1.0"

func main() {
	var (
		dir        = flag.String("dir", "", "data directory (default: %APPDATA%\\PawchiveExtractor)")
		setup      = flag.Bool("setup", false, "store the token and print the pairing code")
		token      = flag.String("token", "", "bot token (setup only; prefer the prompt or PAWCHIVE_BOT_TOKEN)")
		chat       = flag.Int64("chat", 0, "chat id to authorize (setup only)")
		dryRun     = flag.String("dry-run", "", "print the router's reply to a message without network or downloads")
		supervise  = flag.Bool("supervise", false, "restart the bot if it dies (max 3 times in 10 minutes)")
		background = flag.Bool("background", false, "run detached with no console window")
		tray       = flag.Bool("tray", false, "run in the notification area with a menu (no console)")
		console    = flag.Bool("console", false, "run in the foreground with a console window (debug)")
		showVer    = flag.Bool("version", false, "print the version")
	)
	flag.Parse()

	if *showVer {
		fmt.Println("PawchiveBot", version)
		return
	}

	base := *dir
	if base == "" {
		base = core.DefaultDir()
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		fatal(err)
	}
	cfgPath := filepath.Join(base, "bot.json")

	if *setup {
		if err := runSetup(base, cfgPath, *token, *chat); err != nil {
			fatal(err)
		}
		return
	}
	if *dryRun != "" {
		runDry(base, *dryRun)
		return
	}

	cfg, err := bot.LoadConfig(cfgPath)
	if err != nil {
		fatal(err)
	}
	if cfg.Token == "" {
		fmt.Println("No hay token. Ejecuta:  PawchiveBot.exe -setup")
		os.Exit(1)
	}

	if *tray && *supervise {
		fmt.Println("Usa -tray o -supervise, no ambos.")
		return
	}
	// Double-clicking the exe should land in the tray, not leave a console open.
	trayMode := *tray || (!*console && !*background && !*supervise)
	if (*background || trayMode) && os.Getenv("PAWCHIVE_BOT_DAEMON") == "" && hasConsole() {
		if instanceExists() {
			fmt.Println("PawchiveBot ya está en ejecución.")
			return
		}
		if err := detachSelf(); err != nil {
			fatal(err)
		}
		return
	}

	release, ok := singleInstance()
	if !ok {
		fmt.Println("PawchiveBot ya está en ejecución.")
		os.Exit(1)
	}
	defer release()

	if *supervise && os.Getenv("PAWCHIVE_BOT_CHILD") == "" {
		os.Exit(superviseChild())
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	st := &appState{}
	if trayMode {
		done := make(chan struct{})
		go func() {
			defer close(done)
			if err := run(ctx, base, cfgPath, cfg, st); err != nil {
				st.setErr(err.Error())
				fmt.Fprintln(os.Stderr, "error:", err)
			}
		}()
		runTray(ctx, stop, base, cfg, st)
		<-done
		return
	}
	if err := run(ctx, base, cfgPath, cfg, st); err != nil {
		fatal(err)
	}
}

func runSetup(base, cfgPath, token string, chat int64) error {
	cfg, err := bot.LoadConfig(cfgPath)
	if err != nil {
		return err
	}
	if token == "" {
		token = os.Getenv("PAWCHIVE_BOT_TOKEN")
	}
	if token == "" {
		fmt.Print("Token del bot (@BotFather): ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		token = strings.TrimSpace(line)
	}
	if token == "" {
		return fmt.Errorf("falta el token")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := bot.NewClient(token)
	me, err := client.GetMe(ctx)
	if err != nil {
		return redact(fmt.Errorf("el token no funciona: %w", err), token)
	}

	cfg.Token = token
	if chat > 0 {
		cfg.ChatID = chat
		cfg.UserID = chat
		cfg.PairingCode = ""
	}
	if cfg.ChatID == 0 && cfg.PairingCode == "" {
		cfg.PairingCode = bot.NewPairingCode()
	}
	if err := cfg.Save(cfgPath); err != nil {
		return err
	}

	fmt.Printf("\nToken guardado (cifrado con DPAPI) para @%s.\n", me.Username)
	fmt.Println("Datos:", base)
	if cfg.ChatID != 0 {
		fmt.Printf("Chat autorizado: %d\n", cfg.ChatID)
		fmt.Println("\nListo. Ejecuta PawchiveBot.exe")
		return nil
	}
	fmt.Printf("\nCódigo de emparejamiento: %s\n", cfg.PairingCode)
	fmt.Printf("En Telegram, abre @%s y envía:  /start %s\n", me.Username, cfg.PairingCode)
	fmt.Println("Después deja PawchiveBot.exe ejecutándose.")
	if instanceExists() {
		fmt.Println("\nHay un bot en ejecución: reinícialo para aplicar el token nuevo.")
	}
	return nil
}

func run(ctx context.Context, base, cfgPath string, cfg bot.Config, st *appState) error {
	log, err := bot.NewLogger(base)
	if err != nil {
		return err
	}
	defer log.Close()
	log.SetSecret(cfg.Token)

	eng, err := core.Open(base)
	if err != nil {
		return err
	}
	q, err := queue.Open(filepath.Join(base, "queue.json"))
	if err != nil {
		return err
	}
	if n := q.ResetRunning(); n > 0 {
		log.Printf("recovered %d interrupted job(s)", n)
	}
	statePath := filepath.Join(base, "bot-state.json")
	state, err := bot.LoadState(statePath)
	if err != nil {
		log.Printf("state load: %v (starting at offset 0)", err)
		state = bot.State{}
	}

	client := bot.NewClient(cfg.Token)

	router := bot.NewRouter(cfg, q, eng)
	router.Log = log
	router.SaveCfg = func(c bot.Config) error { return c.Save(cfgPath) }
	worker := bot.NewWorker(q, eng, client, router.ChatID, time.Duration(cfg.ProgressSeconds)*time.Second, log)
	worker.MaxPosts = cfg.MaxQueue
	router.Status = worker.Status
	router.Detail = worker.Detail
	router.Mute = worker.Mute
	eng.SetEventSink(worker.OnEvent)
	if st != nil {
		st.set(worker, q)
	}

	me, err := client.GetMe(ctx)
	if err != nil {
		return redact(fmt.Errorf("el token no funciona: %w", err), cfg.Token)
	}
	host, _ := os.Hostname()
	log.Printf("startup: @%s on %s, chat=%d, poll=%ds, progress=%ds, maxQueue=%d",
		me.Username, host, cfg.ChatID, cfg.PollTimeout, cfg.ProgressSeconds, cfg.MaxQueue)
	if cfg.ChatID == 0 {
		log.Printf("not paired yet: send /start <code> from Telegram")
	}
	if err := client.SetMyCommands(ctx, commands); err != nil {
		log.Printf("setMyCommands: %v", err)
	}
	go func() {
		wctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		if err := eng.WarmCreators(wctx); err != nil {
			log.Printf("catalogue: %v", err)
			return
		}
		log.Printf("catalogue ready: %d creators", eng.Cat.Len())
	}()

	go worker.Run(ctx)
	err = poll(ctx, client, router, &state, statePath, log, cfg.PollTimeout)
	log.Printf("stopped")
	return err
}

func poll(ctx context.Context, client *bot.Client, router *bot.Router, state *bot.State, statePath string, log *bot.Logger, pollSeconds int) error {
	wait := time.Second
	connected := false
	for ctx.Err() == nil {
		updates, err := client.GetUpdates(ctx, state.Offset, time.Duration(pollSeconds)*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			log.Printf("getUpdates: %v", err)
			state.LastError = err.Error()
			_ = state.Save(statePath)
			sleepCtx(ctx, wait)
			if wait < 30*time.Second {
				wait *= 2
			}
			continue
		}
		wait = time.Second
		if !connected {
			connected = true
			log.Printf("polling: connected (offset %d)", state.Offset)
		}
		state.LastPollAt = time.Now().UTC()
		state.LastError = ""
		changed := false
		for _, u := range updates {
			if u.UpdateID >= state.Offset {
				state.Offset = u.UpdateID + 1
				changed = true
			}
			for _, r := range router.Handle(ctx, u) {
				deliver(ctx, client, r, log)
			}
		}
		if changed {
			if err := state.Save(statePath); err != nil {
				log.Printf("state save: %v", err)
			}
		}
	}
	return nil
}

func deliver(ctx context.Context, client *bot.Client, r bot.Reply, log *bot.Logger) {
	if r.CallbackID != "" {
		if err := client.AnswerCallback(ctx, r.CallbackID, r.Answer); err != nil {
			log.Printf("answerCallback: %v", err)
		}
	}
	if r.Delete > 0 {
		if err := client.DeleteMessage(ctx, r.ChatID, r.Delete); err != nil {
			log.Printf("delete: %v", err)
		}
	}
	if len(r.Album) > 0 {
		if err := client.SendMediaGroup(ctx, r.ChatID, r.Album); err != nil {
			log.Printf("album: %v", err)
			if _, serr := client.Send(ctx, r.ChatID, "No pude cargar los previews (el sitio puede estar bloqueándolos)."); serr != nil {
				log.Printf("album notice: %v", serr)
			}
		}
		return
	}
	if r.Photo != "" {
		id, err := client.SendPhoto(ctx, r.ChatID, r.Photo, r.Text, r.Keyboard)
		if err == nil {
			if r.Track != nil {
				r.Track(id, true)
			}
			return
		}
		log.Printf("sendPhoto: %v (falling back to text)", err)
	}
	if r.CaptionEdit > 0 {
		if err := client.EditCaption(ctx, r.ChatID, r.CaptionEdit, r.Text, r.Keyboard); err == nil {
			return
		}
	}
	if r.Edit > 0 {
		if err := client.EditMessage(ctx, r.ChatID, r.Edit, r.Text, r.Keyboard); err == nil {
			return
		}
	}
	if r.Text == "" {
		return
	}
	id, err := client.SendMessage(ctx, r.ChatID, r.Text, r.Keyboard)
	if err != nil {
		log.Printf("send: %v", err)
		return
	}
	if r.Track != nil {
		r.Track(id, false)
	}
}

func runDry(base, text string) {
	dir, err := os.MkdirTemp("", "pawchive-bot-dry")
	if err != nil {
		fatal(err)
	}
	q, err := queue.Open(filepath.Join(dir, "queue.json"))
	if err != nil {
		fatal(err)
	}
	cfg := bot.DefaultConfig()
	cfg.ChatID = 1
	cfg.UserID = 1
	cfg.PairingCode = "DRY"
	r := bot.NewRouter(cfg, q, dryEngine{})
	u := bot.Update{Message: &bot.Message{ID: 1, From: &bot.User{ID: 1}, Chat: bot.Chat{ID: 1}, Text: text}}
	replies := r.Handle(context.Background(), u)
	if len(replies) == 0 {
		fmt.Println("(sin respuesta: chat no autorizado)")
		return
	}
	for _, reply := range replies {
		fmt.Println(reply.Text)
		if reply.Keyboard != nil {
			for _, row := range reply.Keyboard.Rows {
				for _, b := range row {
					fmt.Printf("  [%s] %s\n", b.Text, b.Data)
				}
			}
		}
	}
	fmt.Printf("\n(cola: %d; datos temporales: %s)\n", q.Pending(), dir)
}

type dryEngine struct{}

func (dryEngine) Config() core.Config { return core.DefaultConfig() }
func (dryEngine) LoadConfig() error   { return nil }
func (dryEngine) CreatorName(context.Context, string, string) string {
	return "Creador de prueba"
}
func (dryEngine) CreatorTotal(context.Context, string, string) int { return 12 }
func (dryEngine) TopCreators(context.Context, int) ([]core.CreatorHit, error) {
	return []core.CreatorHit{
		{Service: "patreon", User: "1", Name: "Artista de prueba 1", ServiceLabel: "Patreon"},
		{Service: "fanbox", User: "2", Name: "Artista de prueba 2", ServiceLabel: "Fanbox"},
	}, nil
}
func (dryEngine) FindCreators(context.Context, string, int) ([]core.CreatorHit, error) {
	return []core.CreatorHit{
		{Service: "patreon", User: "1", Name: "Artista de prueba 1", ServiceLabel: "Patreon"},
		{Service: "fanbox", User: "2", Name: "Artista de prueba 2", ServiceLabel: "Fanbox"},
	}, nil
}
func (dryEngine) ListPosts(context.Context, string, string, int, string) ([]pawchive.PostSummary, error) {
	return dryPosts(), nil
}
func (dryEngine) SearchPosts(context.Context, string, int) ([]pawchive.PostSummary, error) {
	return dryPosts(), nil
}
func (dryEngine) GetPost(_ context.Context, service, user, id string) (*pawchive.Post, error) {
	return &pawchive.Post{
		ID: id, Service: service, User: user, Title: "Post de prueba", Published: "2026-01-02",
		File:        pawchive.File{Name: "preview.jpg", Path: "/data/preview.jpg"},
		Attachments: []pawchive.File{{Name: "segundo.png", Path: "/data/segundo.png"}},
	}, nil
}
func dryPosts() []pawchive.PostSummary {
	out := make([]pawchive.PostSummary, 0, 7)
	for i := 1; i <= 7; i++ {
		out = append(out, pawchive.PostSummary{
			ID: fmt.Sprintf("%d", 1000+i), Service: "patreon", User: "1",
			Title: fmt.Sprintf("Post de prueba %d", i),
		})
	}
	return out
}
func (dryEngine) DownloadPost(context.Context, core.Request) ([]core.FileResult, error) {
	return nil, nil
}

func superviseChild() int {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "supervisor:", err)
		return 1
	}
	args := make([]string, 0, len(os.Args)-1)
	for _, a := range os.Args[1:] {
		if a != "-supervise" {
			args = append(args, a)
		}
	}
	starts := 0
	window := time.Now()
	for {
		cmd := exec.Command(exe, args...)
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		cmd.Env = append(os.Environ(), "PAWCHIVE_BOT_CHILD=1")
		hideChild(cmd)
		err := cmd.Run()
		if time.Since(window) > 10*time.Minute {
			starts = 0
			window = time.Now()
		}
		starts++
		if starts > 3 {
			fmt.Fprintln(os.Stderr, "supervisor: too many restarts in 10 minutes, giving up")
			return 1
		}
		fmt.Fprintf(os.Stderr, "supervisor: bot exited (%v), restarting in 5s\n", err)
		time.Sleep(5 * time.Second)
	}
}

var commands = []bot.BotCommand{
	{Command: "artistas", Description: "Top 10 de pawchive por popularidad"},
	{Command: "artista", Description: "Buscar un artista por nombre"},
	{Command: "ver", Description: "Navegar posts con previews"},
	{Command: "buscar", Description: "Buscar posts por texto"},
	{Command: "estado", Description: "Qué se está descargando ahora"},
	{Command: "cola", Description: "Trabajos pendientes"},
	{Command: "pausa", Description: "Pausar después del post actual"},
	{Command: "reanudar", Description: "Reanudar la cola"},
	{Command: "cancelar", Description: "Quitar un trabajo de la cola"},
	{Command: "detalle", Description: "Último resumen por post"},
	{Command: "silenciar", Description: "Silenciar avisos (30m, 1h)"},
	{Command: "ayuda", Description: "Cómo usar el bot"},
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

// redact keeps the token out of console text and tray messages. Network errors
// from http.Client include the request URL, which carries the token.
func redact(err error, secret string) error {
	if err == nil || secret == "" {
		return err
	}
	msg := strings.ReplaceAll(err.Error(), secret, "[token]")
	return errors.New(msg)
}
