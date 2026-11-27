package bot

import (
	"fmt"
	"strings"
)

const helpText = `🐾 Pawchive Bot

Envíame:
• Un enlace de post → se encola al momento
• Un enlace de creador → eliges descargar todo o ver sus posts

Navegar
/artistas — top 10 de pawchive por popularidad
/artista <nombre> — buscar un artista por nombre o parecido
/ver <enlace> — lista de posts con previews y páginas
/buscar <texto> — busca posts (dentro del creador abierto o en todo el sitio)

Comandos
/estado — qué se descarga ahora
/cola — trabajos pendientes
/pausa · /reanudar
/cancelar <id> — quitar de la cola (no borra archivos)
/detalle — último resumen por post
/silenciar 1h — silenciar avisos
/ayuda — este mensaje

Las descargas corren en este PC: si está apagado o dormido, no avanza nada.`

// StatusText renders the current work.
func StatusText(s Snapshot, host string, queued int) string {
	var b strings.Builder
	if !s.Running {
		b.WriteString("💤 Sin descargas en curso.\n")
	} else {
		b.WriteString("▶ Descargando\n")
		if s.Creator != "" {
			fmt.Fprintf(&b, "%s", s.Creator)
			if s.PostsTotal > 1 {
				fmt.Fprintf(&b, " · post %d/%d", s.PostsDone+1, s.PostsTotal)
			}
			b.WriteString("\n")
		}
		if s.File != "" {
			fmt.Fprintf(&b, "%s", s.File)
			if s.Percent > 0 {
				fmt.Fprintf(&b, " · %d%%", s.Percent)
			}
			b.WriteString("\n")
		}
		if s.FilesTotal > 0 {
			fmt.Fprintf(&b, "Archivos: %d/%d\n", s.FilesDone, s.FilesTotal)
		}
	}
	fmt.Fprintf(&b, "En cola: %d", queued)
	if s.Failures > 0 {
		fmt.Fprintf(&b, " · fallos: %d", s.Failures)
	}
	if s.Paused {
		b.WriteString("\n⏸ En pausa")
	}
	fmt.Fprintf(&b, "\nPC: %s — si se apaga, se detiene.", host)
	return b.String()
}

// ProgressText is the live message edited during a batch.
func ProgressText(s Snapshot, queued int) string {
	var b strings.Builder
	b.WriteString("⏳ ")
	if s.Creator != "" {
		b.WriteString(s.Creator)
	} else {
		b.WriteString("Descargando")
	}
	if s.PostsTotal > 1 {
		fmt.Fprintf(&b, " · post %d/%d", s.PostsDone+1, s.PostsTotal)
	}
	if s.File != "" {
		fmt.Fprintf(&b, "\n%s", s.File)
		if s.Percent > 0 {
			fmt.Fprintf(&b, " · %d%%", s.Percent)
		}
	}
	if s.FilesTotal > 0 {
		fmt.Fprintf(&b, "\nArchivos: %d/%d", s.FilesDone, s.FilesTotal)
	}
	fmt.Fprintf(&b, "\nEn cola: %d", queued)
	if s.Failures > 0 {
		fmt.Fprintf(&b, " · fallos: %d", s.Failures)
	}
	return b.String()
}

// SummaryText renders the end of a batch.
func SummaryText(creator string, posts int, st StatsView) string {
	if creator == "" {
		creator = "lote"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "✔ Lote terminado — %s\n", creator)
	fmt.Fprintf(&b, "Posts: %d", posts)
	fmt.Fprintf(&b, "\nArchivos: %d · nuevos %d · omitidos %d · duplicados %d · fallos %d",
		st.Files, st.New, st.Skipped, st.Duplicates, st.Failed)
	fmt.Fprintf(&b, "\nTamaño: %s", formatBytes(st.Bytes))
	if st.Failed > 0 {
		b.WriteString("\nFallos: usa /detalle")
	}
	return b.String()
}

// StatsView is the subset of queue.Stats the texts need.
type StatsView struct {
	Files, New, Skipped, Duplicates, Failed int
	Bytes                                   int64
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}
