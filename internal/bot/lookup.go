package bot

import (
	"context"
	"fmt"
	"strings"
)

// artistSearch finds a creator by name: exact, prefix, substring or a close
// spelling. Results are buttons that open the creator's posts.
func (r *Router) artistSearch(ctx context.Context, chat int64, query string) []Reply {
	q := strings.TrimSpace(query)
	if q == "" {
		return r.reply(chat, "Uso: /artista <nombre>  (o envíame el nombre directamente)")
	}
	if r.Cat == nil {
		return r.reply(chat, "El buscador de artistas no está listo.")
	}
	if err := r.Cat.Ensure(ctx, r.E.CreatorCatalogue); err != nil && r.Cat.Len() == 0 {
		return r.reply(chat, "No pude cargar la lista de artistas: "+err.Error())
	}
	hits := r.Cat.Search(q, 10)
	if len(hits) == 0 {
		return r.reply(chat, "No encontré artistas parecidos a “"+q+"”. Prueba con menos letras u otro nombre.")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "🔎 Artistas para “%s”\nElige uno para ver sus posts.\n\n", q)
	var kb [][]Button
	for i, c := range hits {
		name := c.Name
		if name == "" {
			name = c.PublicID
		}
		fmt.Fprintf(&b, "%d. %s · %s\n", i+1, truncRunes(name, 40), serviceLabel(c.Service))
		kb = append(kb, []Button{{
			Text: fmt.Sprintf("%d. %s", i+1, truncRunes(name, 36)),
			Data: "a:" + c.Service + ":" + c.ID,
		}})
	}
	return []Reply{{ChatID: chat, Text: b.String(), Keyboard: &Keyboard{Rows: kb}}}
}

func serviceLabel(s string) string {
	switch s {
	case "patreon":
		return "Patreon"
	case "fanbox":
		return "Fanbox"
	case "discord":
		return "Discord"
	}
	return s
}
