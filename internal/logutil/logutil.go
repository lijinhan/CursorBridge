package logutil

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"cursorbridge/internal/appdir"
	"gopkg.in/natefinch/lumberjack.v2"
)

var (
	mu      sync.Mutex
	logger  *slog.Logger
	logFile *lumberjack.Logger
)

func init() { logger = slog.Default() }

func Init(level string) error {
	mu.Lock()
	defer mu.Unlock()
	var lvl slog.Level
	switch level {
	case "debug":
		lvl = slog.LevelDebug
	case "info":
		lvl = slog.LevelInfo
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	dir, err := appdir.ConfigDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if logFile != nil {
		_ = logFile.Close()
	}
	logFile = &lumberjack.Logger{Filename: filepath.Join(dir, "cursorbridge.log"), MaxSize: 10, MaxBackups: 3, MaxAge: 14}
	w := io.MultiWriter(os.Stderr, logFile)
	handler := slog.NewTextHandler(w, &slog.HandlerOptions{Level: lvl})
	logger = slog.New(handler)
	slog.SetDefault(logger)
	return nil
}

func Close() {
	mu.Lock()
	defer mu.Unlock()
	if logFile != nil {
		logFile.Close()
		logFile = nil
		logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
		slog.SetDefault(logger)
	}
}

func Logger() *slog.Logger {
	mu.Lock()
	defer mu.Unlock()
	return logger
}

func Debug(msg string, args ...any) {
	Logger().Debug(msg, args...)
}

func Info(msg string, args ...any) {
	Logger().Info(msg, args...)
}

func Warn(msg string, args ...any) {
	Logger().Warn(msg, args...)
}

func Error(msg string, args ...any) {
	Logger().Error(msg, args...)
}

// GoproxyLogger adapts slog.Logger to goproxy's Logger interface.
type GoproxyLogger struct{}

func (GoproxyLogger) Printf(format string, args ...any) {
	Logger().Debug("goproxy", "detail", fmt.Sprintf(format, args...))
}
