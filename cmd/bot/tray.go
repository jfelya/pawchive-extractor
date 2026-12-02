package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/getlantern/systray"

	"pawchive-extractor/internal/bot"
	"pawchive-extractor/internal/queue"
)

//go:embed tray.ico
var trayIcon []byte

// appState exposes the running worker/queue to the tray menu.
type appState struct {
	mu  sync.Mutex
	w   *bot.Worker
	q   *queue.Queue
	err string
}

func (s *appState) set(w *bot.Worker, q *queue.Queue) {
	s.mu.Lock()
	s.w, s.q = w, q
	s.mu.Unlock()
}

func (s *appState) setErr(msg string) {
	s.mu.Lock()
	s.err = msg
	s.mu.Unlock()
}

func (s *appState) get() (*bot.Worker, *queue.Queue) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w, s.q
}

// runTray shows the notification-area icon and blocks on the win32 loop while
// the bot runs in another goroutine.
func runTray(ctx context.Context, cancel context.CancelFunc, base string, cfg bot.Config, st *appState) {
	systray.Run(func() {
		systray.SetIcon(trayIcon)
		systray.SetTitle("Pawchive")
		systray.SetTooltip("Pawchive Bot")

		openApp := systray.AddMenuItem("Abrir Pawchive Extractor", "")
		openFolder := systray.AddMenuItem("Abrir carpeta de descargas", "")
		openLogs := systray.AddMenuItem("Abrir logs", "")
		systray.AddSeparator()
		status := systray.AddMenuItem("Iniciando…", "")
		status.Disable()
		systray.AddSeparator()
		quit := systray.AddMenuItem("Salir", "")

		go func() {
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			last := ""
			for {
				select {
				case <-ctx.Done():
					systray.Quit()
					return
				case <-quit.ClickedCh:
					cancel()
					systray.Quit()
					return
				case <-openApp.ClickedCh:
					if err := openAppWindow(); err != nil {
						status.SetTitle("No encuentro PawchiveExtractor.exe")
					}
				case <-openFolder.ClickedCh:
					openExplorer(downloadFolder(base))
				case <-openLogs.ClickedCh:
					openExplorer(filepath.Join(base, "logs"))
				case <-ticker.C:
					line := trayStatus(st)
					if line != last {
						status.SetTitle(line)
						last = line
					}
				}
			}
		}()
	}, func() {
		cancel()
	})
}

func trayStatus(st *appState) string {
	st.mu.Lock()
	errMsg := st.err
	st.mu.Unlock()
	if errMsg != "" {
		return "Error: " + clip(errMsg, 60)
	}
	w, q := st.get()
	if q == nil {
		return "Iniciando…"
	}
	parts := []string{fmt.Sprintf("Cola: %d", q.Queued())}
	if q.Paused() {
		parts = append(parts, "pausado")
	}
	if w != nil {
		s := w.Status()
		switch {
		case s.Running && s.Percent > 0:
			parts = append(parts, fmt.Sprintf("descargando %d%%", s.Percent))
		case s.Running:
			parts = append(parts, "descargando")
		default:
			parts = append(parts, "en espera")
		}
	}
	return strings.Join(parts, " · ")
}

// openAppWindow launches the desktop app that sits next to the bot binary.
func openAppWindow() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	p := filepath.Join(filepath.Dir(exe), "PawchiveExtractor.exe")
	if _, err := os.Stat(p); err != nil {
		wd, _ := os.Getwd()
		alt := filepath.Join(wd, "PawchiveExtractor.exe")
		if _, e := os.Stat(alt); e != nil {
			return err
		}
		p = alt
	}
	return exec.Command(p).Start()
}

func openExplorer(path string) {
	if path == "" {
		return
	}
	_ = exec.Command("explorer.exe", path).Start()
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// downloadFolder reads the app config so the tray opens the real destination.
func downloadFolder(base string) string {
	b, err := os.ReadFile(filepath.Join(base, "config.json"))
	if err == nil {
		var cfg struct {
			DestRoot string `json:"destRoot"`
		}
		if json.Unmarshal(b, &cfg) == nil && cfg.DestRoot != "" {
			return cfg.DestRoot
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Documents", "Pawchive")
}
