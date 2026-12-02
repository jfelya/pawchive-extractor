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
	hits, err := r.E.FindCreators(ctx, q, 10)
	if err != nil {
		return r.reply(chat, "No pude buscar artistas: "+err.Error())
	}
	if len(hits) == 0 {
		return r.reply(chat, "No encontré artistas parecidos a “"+q+"”. Prueba con menos letras u otro nombre.")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "🔎 Artistas para “%s”\nElige uno para ver sus posts.\n\n", q)
	var kb [][]Button
	for i, h := range hits {
		name := h.Name
		if name == "" {
			name = h.User
		}
		fmt.Fprintf(&b, "%d. %s · %s\n", i+1, truncRunes(name, 40), h.ServiceLabel)
		kb = append(kb, []Button{{
			Text: fmt.Sprintf("%d. %s", i+1, truncRunes(name, 36)),
			Data: "a:" + h.Service + ":" + h.User,
		}})
	}
	return []Reply{{ChatID: chat, Text: b.String(), Keyboard: &Keyboard{Rows: kb}}}
}
