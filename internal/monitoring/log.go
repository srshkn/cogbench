package monitoring

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

type Logger struct {
	mu     sync.Mutex
	output io.Writer
}

func New(w io.Writer) *Logger {
	return &Logger{
		output: w,
	}
}

func (l *Logger) Write(event map[string]any) error {
	event["time"] = time.Now().UTC()

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode monitoring event: %w", err)
	}

	data = append(data, '\n')

	l.mu.Lock()
	defer l.mu.Unlock()

	n, err := l.output.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}

	if err != nil {
		return fmt.Errorf("write monitoring event: %w", err)
	}

	return nil
}

func Open() (*os.File, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find monitoring directory: %w", err)
	}

	var dir string

	switch runtime.GOOS {
	case "darwin":
		dir = filepath.Join(home, "Library", "Logs", "CogBench")

	case "linux":
		base := os.Getenv("XDG_STATE_HOME")
		if !filepath.IsAbs(base) {
			base = filepath.Join(home, ".local", "state")
		}
		dir = filepath.Join(base, "cogbench")

	case "windows":
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = filepath.Join(home, "AppData", "Local")
		}
		dir = filepath.Join(base, "CogBench", "Logs")

	default:
		return nil, fmt.Errorf("unsupported operating system: %s", runtime.GOOS)

	}

	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create monitoring directory: %w", err)
	}

	f, err := os.OpenFile(filepath.Join(dir, "cogbench.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("open monitoring log: %w", err)
	}

	return f, nil
}
