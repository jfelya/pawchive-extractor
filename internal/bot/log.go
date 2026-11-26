package bot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Logger writes one line per event to a rotating file and never includes the
// token.
type Logger struct {
	mu     sync.Mutex
	dir    string
	secret string
	f      *os.File
	size   int64
	day    string
}

const maxLogBytes = 2 << 20

// NewLogger opens today's log inside dir/logs.
func NewLogger(dir string) (*Logger, error) {
	l := &Logger{dir: filepath.Join(dir, "logs")}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return nil, err
	}
	if err := l.openLocked(); err != nil {
		return nil, err
	}
	l.trimLogs()
	return l, nil
}

// SetSecret registers the token so it can be redacted from every line.
func (l *Logger) SetSecret(s string) {
	l.mu.Lock()
	l.secret = s
	l.mu.Unlock()
}

// Printf writes one timestamped line.
func (l *Logger) Printf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.secret != "" {
		format = strings.ReplaceAll(format, l.secret, "[token]")
	}
	line := time.Now().Format("2006-01-02 15:04:05") + " " + fmt.Sprintf(format, args...)
	var b []byte
	if l.secret != "" {
		b = []byte(strings.ReplaceAll(line, l.secret, "[token]") + "\n")
	} else {
		b = []byte(line + "\n")
	}
	if l.f == nil {
		if err := l.openLocked(); err != nil {
			fmt.Print(string(b))
			return
		}
	}
	n, err := l.f.Write(b)
	l.size += int64(n)
	if err != nil {
		fmt.Print(string(b))
		return
	}
	if l.size >= maxLogBytes {
		l.rotateLocked()
	}
}

// Close flushes and closes the file.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

func (l *Logger) openLocked() error {
	day := time.Now().Format("20060102")
	path := filepath.Join(l.dir, "bot-"+day+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	st, _ := f.Stat()
	l.f = f
	l.day = day
	if st != nil {
		l.size = st.Size()
	}
	return nil
}

func (l *Logger) rotateLocked() {
	if l.f == nil {
		return
	}
	path := l.f.Name()
	l.f.Close()
	l.f = nil
	_ = os.Remove(path + ".1")
	_ = os.Rename(path, path+".1")
	_ = l.openLocked()
}

// trimLogs keeps the most recent files when a new day starts.
func (l *Logger) trimLogs() {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "bot-") && strings.HasSuffix(e.Name(), ".log") {
			names = append(names, e.Name())
		}
	}
	if len(names) <= 7 {
		return
	}
	for _, n := range names[:len(names)-7] {
		_ = os.Remove(filepath.Join(l.dir, n))
	}
}
