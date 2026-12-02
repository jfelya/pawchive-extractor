package bot

import (
	"context"
	"fmt"
	"strings"

	"pawchive-extractor/internal/core"
	"pawchive-extractor/internal/pawchive"
	"pawchive-extractor/internal/queue"
	"pawchive-extractor/internal/resolve"
)

const (
	pageSize     = 8
	filePageSize = 8
)

// browseSession is one chat's position in the browser.
type browseSession struct {
	Service string
	User    string
	Creator string
	Query   string

	Posts   []pawchive.PostSummary
	Page    int
	Total   int
	HasMore bool
	ListMsg int

	Post      *pawchive.Post
	Files     []pawchive.File
	FilePage  int
	Selected  map[int]bool
	PostMsg   int
	PostPhoto bool
}

func (r *Router) session(chat int64) *browseSession {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions == nil {
		r.sessions = map[int64]*browseSession{}
	}
	s := r.sessions[chat]
	if s == nil {
		s = &browseSession{Selected: map[int]bool{}}
		r.sessions[chat] = s
	}
	return s
}

func (r *Router) dropSession(chat int64) {
	r.mu.Lock()
	delete(r.sessions, chat)
	r.mu.Unlock()
}

// view starts or refreshes a creator browser, or opens a post URL directly.
func (r *Router) view(ctx context.Context, chat int64, raw string) []Reply {
	if strings.TrimSpace(raw) == "" {
		s := r.session(chat)
		if len(s.Posts) > 0 {
			return []Reply{r.listReply(chat, s)}
		}
		return r.reply(chat, "Uso: /ver <enlace de creador o de post>")
	}
	p := core.ParseInput(raw)
	switch p["kind"] {
	case "post":
		if !r.validTarget(p["service"], p["user"], p["post"]) {
			return r.reply(chat, "Ese enlace de post no parece válido.")
		}
		name := r.E.CreatorName(ctx, p["service"], p["user"])
		if name == "" {
			name = p["user"]
		}
		return r.openByID(ctx, chat, p["service"], p["user"], p["post"], name)
	case "creator":
		if !r.validTarget(p["service"], p["user"], "") {
			return r.reply(chat, "Ese enlace de creador no parece válido.")
		}
		return r.startCreator(ctx, chat, p["service"], p["user"])
	}
	return r.reply(chat, "Envíame /ver con un enlace de creador o de post.")
}

func (r *Router) startCreator(ctx context.Context, chat int64, service, user string) []Reply {
	if !core.ValidService(service) || !idRe.MatchString(user) {
		return r.reply(chat, "Ese creador no parece válido.")
	}
	name := r.E.CreatorName(ctx, service, user)
	if name == "" {
		name = user
	}
	posts, err := r.E.ListPosts(ctx, service, user, 0, "")
	if err != nil {
		return r.reply(chat, "No pude leer el creador: "+err.Error())
	}
	if len(posts) == 0 {
		return r.reply(chat, name+" no tiene posts visibles.")
	}
	s := r.session(chat)
	*s = browseSession{
		Service: service, User: user, Creator: name,
		Posts: posts, Selected: map[int]bool{},
		Total:   r.E.CreatorTotal(ctx, service, user),
		HasMore: len(posts) == pawchive.PageSize,
	}
	return []Reply{r.listReply(chat, s)}
}

func (r *Router) fetchPosts(ctx context.Context, service, user, query string, max int) ([]pawchive.PostSummary, error) {
	var out []pawchive.PostSummary
	for offset := 0; offset < max; offset += pawchive.PageSize {
		posts, err := r.E.ListPosts(ctx, service, user, offset, query)
		if err != nil {
			return nil, err
		}
		out = append(out, posts...)
		if len(posts) < pawchive.PageSize {
			break
		}
	}
	if len(out) > max {
		out = out[:max]
	}
	return out, nil
}

func (r *Router) search(ctx context.Context, chat int64, query string) []Reply {
	q := strings.TrimSpace(query)
	if q == "" {
		return r.reply(chat, "Uso: /buscar <texto>  (si antes abriste un creador con /ver, busca dentro de él)")
	}
	s := r.session(chat)
	if s.Service != "" && s.User != "" {
		posts, err := r.fetchPosts(ctx, s.Service, s.User, q, 100)
		if err != nil {
			return r.reply(chat, "La búsqueda falló: "+err.Error())
		}
		if len(posts) == 0 {
			return r.reply(chat, "Sin resultados de “"+q+"” en "+s.Creator+".")
		}
		s.Posts = posts
		s.Page = 0
		s.Query = q
		s.Total = 0
		s.HasMore = false
		return []Reply{r.listReply(chat, s)}
	}
	posts, err := r.E.SearchPosts(ctx, q, 0)
	if err != nil {
		return r.reply(chat, "La búsqueda falló: "+err.Error())
	}
	if len(posts) == 0 {
		return r.reply(chat, "Sin resultados de “"+q+"”.")
	}
	*s = browseSession{Creator: "Búsqueda: " + q, Query: q, Posts: posts, Selected: map[int]bool{}}
	return []Reply{r.listReply(chat, s)}
}

func (r *Router) listReply(chat int64, s *browseSession) Reply {
	pages := 0
	if s.Total > 0 {
		pages = (s.Total + pageSize - 1) / pageSize
	}
	if pages == 0 {
		pages = (len(s.Posts) + pageSize - 1) / pageSize
		if s.HasMore {
			pages++
		}
	}
	if pages == 0 {
		pages = 1
	}
	if s.Page >= pages {
		s.Page = pages - 1
	}
	if s.Page < 0 {
		s.Page = 0
	}
	start := s.Page * pageSize
	end := start + pageSize
	if end > len(s.Posts) {
		end = len(s.Posts)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "🖼 %s\n", s.Creator)
	if s.Query != "" {
		fmt.Fprintf(&b, "“%s” · ", s.Query)
	}
	fmt.Fprintf(&b, "%d posts · página %d/%d\n\n", len(s.Posts), s.Page+1, pages)
	var rows [][]Button
	for i := start; i < end; i++ {
		ps := s.Posts[i]
		title := ps.Title
		if title == "" {
			title = "post " + ps.ID
		}
		fmt.Fprintf(&b, "%d. %s\n", i-start+1, truncRunes(title, 70))
		rows = append(rows, []Button{{Text: fmt.Sprintf("%d. %s", i-start+1, truncRunes(title, 40)), Data: fmt.Sprintf("o:%d", i)}})
	}

	var nav []Button
	if s.Page > 0 {
		nav = append(nav, Button{Text: "◀", Data: fmt.Sprintf("p:%d", s.Page-1)})
	}
	if s.Page < pages-1 {
		nav = append(nav, Button{Text: "▶", Data: fmt.Sprintf("p:%d", s.Page+1)})
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	return Reply{
		ChatID:   chat,
		Text:     b.String(),
		Keyboard: &Keyboard{Rows: rows},
		Track:    func(id int, _ bool) { s.ListMsg = id },
	}
}

func (r *Router) openByID(ctx context.Context, chat int64, service, user, postID, creator string) []Reply {
	post, err := r.E.GetPost(ctx, service, user, postID)
	if err != nil {
		return r.reply(chat, "No pude abrir el post: "+err.Error())
	}
	s := r.session(chat)
	if creator == "" {
		creator = s.Creator
	}
	if creator == "" {
		creator = r.E.CreatorName(ctx, service, user)
	}
	if creator == "" {
		creator = user
	}
	prev := s.PostMsg
	s.Service, s.User, s.Creator = service, user, creator
	s.Post = post
	s.Files = post.Files()
	s.FilePage = 0
	s.Selected = map[int]bool{}
	s.PostMsg, s.PostPhoto = 0, false
	if len(s.Files) == 0 {
		return r.reply(chat, "Ese post no tiene archivos.")
	}
	out := r.postReply(chat, s)
	out.Delete = prev
	return []Reply{out}
}

func (r *Router) openIndex(ctx context.Context, chat int64, idx int) []Reply {
	s := r.session(chat)
	if idx < 0 || idx >= len(s.Posts) {
		return []Reply{{ChatID: chat, Answer: "Ese post ya no está en la lista."}}
	}
	ps := s.Posts[idx]
	svc, usr := ps.Service, ps.User
	if svc == "" {
		svc, usr = s.Service, s.User
	}
	creator := s.Creator
	if s.Service == "" {
		// Global search: resolve the real creator name so downloads land where
		// the desktop app would put them.
		creator = r.E.CreatorName(ctx, svc, usr)
		if creator == "" {
			creator = usr
		}
	}
	return r.openByID(ctx, chat, svc, usr, ps.ID, creator)
}

func (r *Router) postReply(chat int64, s *browseSession) Reply {
	text := postCaption(s)
	rows := fileKeyboard(s)
	rep := Reply{ChatID: chat, Text: text, Keyboard: &Keyboard{Rows: rows}}

	// First screen of the post: show its first preview as a photo.
	if s.PostMsg == 0 {
		if url := previewURL(s.Files, -1); url != "" {
			rep.Photo = url
			rep.Track = func(id int, photo bool) { s.PostMsg = id; s.PostPhoto = photo }
			return rep
		}
	}
	if s.PostPhoto {
		rep.CaptionEdit = s.PostMsg
	} else {
		rep.Edit = s.PostMsg
	}
	rep.Track = func(id int, photo bool) { s.PostMsg = id; s.PostPhoto = photo }
	return rep
}

func postCaption(s *browseSession) string {
	var b strings.Builder
	title := s.Post.Title
	if title == "" {
		title = "post " + s.Post.ID
	}
	fmt.Fprintf(&b, "%s\n", truncRunes(title, 60))
	date := s.Post.Published
	if len(date) >= 10 {
		date = date[:10]
	}
	if date != "" {
		fmt.Fprintf(&b, "%s · ", date)
	}
	pages := filePages(s.Files)
	if s.FilePage >= pages {
		s.FilePage = pages - 1
	}
	if s.FilePage < 0 {
		s.FilePage = 0
	}
	fmt.Fprintf(&b, "%d archivos", len(s.Files))
	if pages > 1 {
		fmt.Fprintf(&b, " · página %d/%d", s.FilePage+1, pages)
	}
	b.WriteString("\n\n")
	start, end := fileRange(s.Files, s.FilePage)
	for i := start; i < end; i++ {
		box := "☐"
		if s.Selected[i] {
			box = "☑"
		}
		fmt.Fprintf(&b, "%s %02d. %s\n", box, i+1, truncRunes(s.Files[i].Name, 46))
	}
	out := b.String()
	if len([]rune(out)) > 1000 {
		out = string([]rune(out)[:999]) + "…"
	}
	return out
}

func filePages(files []pawchive.File) int {
	if len(files) == 0 {
		return 1
	}
	return (len(files) + filePageSize - 1) / filePageSize
}

func fileRange(files []pawchive.File, page int) (int, int) {
	start := page * filePageSize
	if start > len(files) {
		start = len(files)
	}
	end := start + filePageSize
	if end > len(files) {
		end = len(files)
	}
	return start, end
}

func fileKeyboard(s *browseSession) [][]Button {
	var rows [][]Button
	start, end := fileRange(s.Files, s.FilePage)
	for i := start; i < end; i++ {
		box := "☐"
		if s.Selected[i] {
			box = "☑"
		}
		rows = append(rows, []Button{{
			Text: fmt.Sprintf("%s %02d %s", box, i+1, truncRunes(s.Files[i].Name, 34)),
			Data: fmt.Sprintf("t:%d", i),
		}})
	}
	if pages := filePages(s.Files); pages > 1 {
		var nav []Button
		if s.FilePage > 0 {
			nav = append(nav, Button{Text: "◀ Archivos", Data: fmt.Sprintf("f:%d", s.FilePage-1)})
		}
		if s.FilePage < pages-1 {
			nav = append(nav, Button{Text: "Archivos ▶", Data: fmt.Sprintf("f:%d", s.FilePage+1)})
		}
		if len(nav) > 0 {
			rows = append(rows, nav)
		}
	}
	sel := 0
	for _, v := range s.Selected {
		if v {
			sel++
		}
	}
	download := Button{Text: "⬇️ Todo", Data: "d:all"}
	if sel > 0 {
		download = Button{Text: fmt.Sprintf("⬇️ Seleccionados (%d)", sel), Data: "d:sel"}
	}
	rows = append(rows, []Button{download})
	if len(s.Files) > 1 {
		rows = append(rows, []Button{{Text: "🖼 Previews", Data: "x"}})
	}
	rows = append(rows, []Button{{Text: "◀ Volver", Data: "b"}})
	return rows
}

func previewURL(files []pawchive.File, skip int) string {
	for i, f := range files {
		if i == skip || f.Path == "" || !resolve.IsImage(f.Name) {
			continue
		}
		return resolve.ThumbnailBase + f.Path
	}
	return ""
}

func previewURLs(files []pawchive.File, max int) []string {
	var out []string
	for _, f := range files {
		if f.Path == "" || !resolve.IsImage(f.Name) {
			continue
		}
		out = append(out, resolve.ThumbnailBase+f.Path)
		if len(out) == max {
			break
		}
	}
	return out
}

func (r *Router) browseCallback(ctx context.Context, cb *CallbackQuery) []Reply {
	chat := r.Cfg.ChatID
	s := r.session(chat)
	data := cb.Data
	parts := strings.SplitN(data, ":", 2)

	switch parts[0] {
	case "p":
		var n int
		fmt.Sscanf(parts[len(parts)-1], "%d", &n)
		r.ensurePosts(ctx, s, n)
		s.Page = n
		rep := r.listReply(chat, s)
		rep.Edit = s.ListMsg
		rep.CallbackID = cb.ID
		return []Reply{rep}
	case "a":
		seg := strings.SplitN(data, ":", 3)
		if len(seg) != 3 {
			return []Reply{{ChatID: chat, Answer: "Artista inválido.", CallbackID: cb.ID}}
		}
		out := r.startCreator(ctx, chat, seg[1], seg[2])
		for i := range out {
			out[i].CallbackID = cb.ID
		}
		return out
	case "r":
		out := r.artists(ctx, chat)
		for i := range out {
			out[i].CallbackID = cb.ID
		}
		return out
	case "o":
		var idx int
		fmt.Sscanf(parts[len(parts)-1], "%d", &idx)
		out := r.openIndex(ctx, chat, idx)
		for i := range out {
			out[i].CallbackID = cb.ID
		}
		return out
	case "t":
		var idx int
		fmt.Sscanf(parts[len(parts)-1], "%d", &idx)
		if idx >= 0 && idx < len(s.Files) {
			s.Selected[idx] = !s.Selected[idx]
		}
		rep := r.postReply(chat, s)
		rep.CallbackID = cb.ID
		return []Reply{rep}
	case "f":
		var n int
		fmt.Sscanf(parts[len(parts)-1], "%d", &n)
		if n >= 0 && n < filePages(s.Files) {
			s.FilePage = n
		}
		rep := r.postReply(chat, s)
		rep.CallbackID = cb.ID
		return []Reply{rep}
	case "d":
		if s.Post == nil {
			return []Reply{{ChatID: chat, Answer: "Abre un post primero."}}
		}
		var paths []string
		if parts[1] == "sel" {
			for i, on := range s.Selected {
				if on && i < len(s.Files) {
					paths = append(paths, s.Files[i].Path)
				}
			}
			if len(paths) == 0 {
				return []Reply{{ChatID: chat, Answer: "Marca algún archivo."}}
			}
		}
		title := s.Post.Title
		if title == "" {
			title = "post " + s.Post.ID
		}
		_, err := r.Q.Add([]queue.Job{{
			Kind: queue.KindPost, Service: s.Service, User: s.User, Creator: s.Creator,
			PostID: s.Post.ID, Title: title, Paths: paths,
		}})
		if err != nil {
			return []Reply{{ChatID: chat, Text: "No pude encolar: " + err.Error(), CallbackID: cb.ID}}
		}
		n := len(paths)
		if n == 0 {
			n = len(s.Files)
		}
		rep := r.postReply(chat, s)
		rep.CallbackID = cb.ID
		rep.Answer = fmt.Sprintf("Encolado (%d archivos)", n)
		rep.Text = rep.Text + "\n\n⏳ En cola…"
		return []Reply{rep}
	case "x":
		if s.Post == nil {
			return []Reply{{ChatID: chat, Answer: "Abre un post primero."}}
		}
		urls := previewURLs(s.Files, 8)
		if len(urls) == 0 {
			return []Reply{{ChatID: chat, Answer: "Este post no tiene previews."}}
		}
		return []Reply{{ChatID: chat, Album: urls, CallbackID: cb.ID}}
	case "b":
		rep := r.listReply(chat, s)
		rep.Edit = s.ListMsg
		rep.Delete = s.PostMsg
		rep.CallbackID = cb.ID
		s.Post, s.Files, s.Selected, s.PostMsg, s.PostPhoto = nil, nil, map[int]bool{}, 0, false
		s.FilePage = 0
		return []Reply{rep}
	}
	return []Reply{{ChatID: chat, Answer: "Ese botón ya no vale."}}
}

// ensurePosts lazily loads the API page that contains the requested page, so
// creators with hundreds of posts do not cost 10+ requests up front.
func (r *Router) ensurePosts(ctx context.Context, s *browseSession, page int) {
	if !s.HasMore || s.Query != "" {
		return
	}
	need := (page + 1) * pageSize
	for s.HasMore && len(s.Posts) < need {
		more, err := r.E.ListPosts(ctx, s.Service, s.User, len(s.Posts), "")
		if err != nil {
			return
		}
		s.Posts = append(s.Posts, more...)
		if len(more) < pawchive.PageSize {
			s.HasMore = false
		}
	}
}

// artists shows the site's current top creators by popularity.
func (r *Router) artists(ctx context.Context, chat int64) []Reply {
	hits, err := r.E.TopCreators(ctx, 10)
	if err != nil {
		return r.reply(chat, "No pude leer el top de pawchive: "+err.Error())
	}
	if len(hits) == 0 {
		return r.reply(chat, "El sitio no devolvió artistas ahora mismo.")
	}
	var b strings.Builder
	b.WriteString("🏆 Top 10 de pawchive\nPor popularidad. Pulsa uno para ver sus posts.\n\n")
	var kb [][]Button
	for i, h := range hits {
		name := h.Name
		if name == "" {
			name = h.User
		}
		fmt.Fprintf(&b, "%d. %s · %s\n", i+1, truncRunes(name, 40), h.ServiceLabel)
		kb = append(kb, []Button{{Text: fmt.Sprintf("%d. %s", i+1, truncRunes(name, 36)), Data: "a:" + h.Service + ":" + h.User}})
	}
	kb = append(kb, []Button{{Text: "🔄 Actualizar", Data: "r:top"}})
	rep := Reply{ChatID: chat, Text: b.String(), Keyboard: &Keyboard{Rows: kb}}
	r.mu.Lock()
	if r.topMsg == nil {
		r.topMsg = map[int64]int{}
	}
	rep.Edit = r.topMsg[chat]
	r.mu.Unlock()
	rep.Track = func(id int, _ bool) {
		r.mu.Lock()
		r.topMsg[chat] = id
		r.mu.Unlock()
	}
	return []Reply{rep}
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
