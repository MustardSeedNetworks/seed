// Package logging provides structured logging with automatic redaction of sensitive data.
//
// This package wraps Go's log/slog with automatic sensitive data redaction
// (foundation pkg/redact),
// request ID correlation, and configurable output formats (text/JSON).
//
// # Attacker-controlled values are safe to log
//
// Callers may pass request-derived values — paths, user agents, usernames —
// as attributes without sanitizing them first. Every record leaves the process
// through an encoder that escapes control characters: [slog.TextHandler] or
// [slog.JSONHandler] for the file and stdout sinks, and encoding/json for the
// UI stream via [LogBroadcaster]. A value carrying a newline is escaped, not
// emitted raw, so it cannot become a log line of its own.
//
// This is why seed's CodeQL go/log-injection alerts are dismissed as false
// positives: the query does not model the encoder. The property is pinned by
// TestLogValuesCannotForgeAnEntry and TestStreamedLogValuesCannotForgeAnEntry
// in log_injection_test.go — a handler that wrote values through unescaped
// would fail both. Do not add a sink that bypasses those encoders.
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"

	"github.com/MustardSeedNetworks/foundation/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/foundation/pkg/logsetup"
	"github.com/MustardSeedNetworks/foundation/pkg/redact"
	"gopkg.in/natefinch/lumberjack.v2"
)

const (
	// defaultLogMaxSizeMB is the maximum size in megabytes per log file before rotation.
	// Limits individual log file sizes to prevent disk exhaustion.
	defaultLogMaxSizeMB = 100

	// defaultLogMaxBackups is the number of old log files to retain after rotation.
	// Balances disk usage with log history availability.
	defaultLogMaxBackups = 5

	// defaultLogMaxAgeDays is the number of days to keep old log files.
	// Files older than this are automatically deleted during rotation.
	defaultLogMaxAgeDays = 30
)

// LoggingConfig contains logging configuration options.
//
//nolint:revive // stuttering: keeping name for backward compatibility.
type LoggingConfig struct {
	Level      string    `yaml:"level"`       // DEBUG, INFO, WARN, ERROR (default: INFO)
	Format     string    `yaml:"format"`      // text or json (default: json)
	AddSource  bool      `yaml:"add_source"`  // Include file:line in logs
	File       string    `yaml:"file"`        // Log file path (empty = stdout only)
	MaxSize    int       `yaml:"max_size"`    // Max MB per log file before rotation
	MaxBackups int       `yaml:"max_backups"` // Number of old files to keep
	MaxAge     int       `yaml:"max_age"`     // Days to keep old files
	Compress   bool      `yaml:"compress"`    // Compress rotated files
	Writer     io.Writer `yaml:"-"`           // Override output writer (for testing, default: os.Stdout)
}

// DefaultLoggingConfig returns sensible defaults for logging.
func DefaultLoggingConfig() *LoggingConfig {
	return &LoggingConfig{
		Level:      "info",
		Format:     "json",
		AddSource:  false,
		File:       "",
		MaxSize:    defaultLogMaxSizeMB,
		MaxBackups: defaultLogMaxBackups,
		MaxAge:     defaultLogMaxAgeDays,
		Compress:   true,
	}
}

// contextKey is a type for context keys to avoid collisions.
type contextKey string

const (
	// userIDKey is the context key for user IDs.
	userIDKey contextKey = "user_id"
)

// loggerState holds the encapsulated logger state.
type loggerState struct {
	logger *slog.Logger
	mu     sync.RWMutex
}

// Logger accessor functions use closure-encapsulated state for thread-safe singleton access.
// getLogger returns the global logger instance.
// setLogger sets the global logger instance.
// clearLogger resets the global logger to nil.
//
//nolint:gochecknoglobals // Intentional thread-safe singleton; clearLogger is test-only.
var (
	getLogger, setLogger, clearLogger = func() (
		func() *slog.Logger,
		func(*slog.Logger),
		func(),
	) {
		state := &loggerState{}

		getLoggerFn := func() *slog.Logger {
			state.mu.RLock()
			defer state.mu.RUnlock()
			return state.logger
		}

		setLoggerFn := func(l *slog.Logger) {
			state.mu.Lock()
			defer state.mu.Unlock()
			state.logger = l
		}

		clearLoggerFn := func() {
			state.mu.Lock()
			defer state.mu.Unlock()
			state.logger = nil
		}

		return getLoggerFn, setLoggerFn, clearLoggerFn
	}()
)

// newRedactor is the shared redactor plus the names seed's own copy redacted
// beyond the shared vocabulary, so the move to foundation redacts no less:
// "auth" anywhere in a name (oauth=, author), client_id, and any field whose
// name contains "key" inside a logged map or struct.
func newRedactor() *redact.Redactor {
	return redact.New(redact.Options{
		Names:         []string{"auth", "client_id"},
		ValueKeyNames: []string{"key"},
	})
}

// InitLogger initializes the global structured logger with the given configuration.
// It sets up output writers (file and/or stdout), log rotation, and redaction.
func InitLogger(cfg *LoggingConfig) error {
	return initLogger(cfg, nil)
}

// initLogger installs the process logger: the encoder for cfg's output and
// format, the UI stream tee when broadcaster is set, and the redactor outside
// both, so neither the sinks nor the stream see a secret.
func initLogger(cfg *LoggingConfig, broadcaster *LogBroadcaster) error {
	if cfg == nil {
		cfg = DefaultLoggingConfig()
	}
	level, err := logsetup.ParseLevel(cfg.Level)
	if err != nil {
		return err
	}
	format, err := logsetup.ParseFormat(cfg.Format)
	if err != nil {
		return err
	}

	// Determine output writers
	var writers []io.Writer
	if cfg.Writer != nil {
		writers = append(writers, cfg.Writer)
	} else {
		writers = append(writers, os.Stdout)
	}

	// Add file writer with rotation if configured (fixes #714)
	// Log rotation policy:
	// - Rotates when file reaches MaxSize MB
	// - Keeps up to MaxBackups old log files
	// - Deletes files older than MaxAge days
	// - Compresses rotated files if Compress is true
	if cfg.File != "" {
		fileWriter := &lumberjack.Logger{
			Filename:   cfg.File,
			MaxSize:    cfg.MaxSize,    // MB per log file before rotation
			MaxBackups: cfg.MaxBackups, // Number of old files to keep
			MaxAge:     cfg.MaxAge,     // Days to keep old files
			Compress:   cfg.Compress,   // Compress rotated files
		}
		writers = append(writers, fileWriter)
	}

	output := io.MultiWriter(writers...)
	handler := logsetup.Encoder(output, format, &slog.HandlerOptions{Level: level, AddSource: cfg.AddSource})
	if broadcaster != nil {
		handler = NewStreamingHandler(handler, broadcaster)
	}
	logger := slog.New(newRedactor().NewHandler(handler))
	setLogger(logger)
	slog.SetDefault(logger)
	return nil
}

// GetLogger returns the global logger instance.
// If InitLogger hasn't been called, returns [slog.Default]().
func GetLogger() *slog.Logger {
	if logger := getLogger(); logger != nil {
		return logger
	}
	return slog.Default()
}

// RequestIDFromContext returns the ID the route Registrar assigned to the
// request, or "" outside one. The Registrar owns request IDs and the access
// log line; logs only read them.
func RequestIDFromContext(ctx context.Context) string {
	return route.RequestID(ctx)
}

// WithUserID returns a new context with the given user ID.
func WithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// UserIDFromContext extracts the user ID from the context.
func UserIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(userIDKey).(string); ok {
		return id
	}
	return ""
}

// FromContext returns a logger with contextual information (request ID, user ID).
// This is the preferred way to get a logger in HTTP handlers.
func FromContext(ctx context.Context) *slog.Logger {
	logger := GetLogger()
	if requestID := RequestIDFromContext(ctx); requestID != "" {
		logger = logger.With("request_id", requestID)
	}
	if userID := UserIDFromContext(ctx); userID != "" {
		logger = logger.With("user_id", userID)
	}
	return logger
}

// Debug logs a debug message.
func Debug(msg string, args ...any) {
	GetLogger().Debug(msg, args...)
}

// Info logs an info message.
func Info(msg string, args ...any) {
	GetLogger().Info(msg, args...)
}

// Warn logs a warning message.
func Warn(msg string, args ...any) {
	GetLogger().Warn(msg, args...)
}

// Error logs an error message.
func Error(msg string, args ...any) {
	GetLogger().Error(msg, args...)
}

// DebugContext logs a debug message with context (includes request_id if present).
func DebugContext(ctx context.Context, msg string, args ...any) {
	FromContext(ctx).DebugContext(ctx, msg, args...)
}

// InfoContext logs an info message with context (includes request_id if present).
func InfoContext(ctx context.Context, msg string, args ...any) {
	FromContext(ctx).InfoContext(ctx, msg, args...)
}

// WarnContext logs a warning message with context (includes request_id if present).
func WarnContext(ctx context.Context, msg string, args ...any) {
	FromContext(ctx).WarnContext(ctx, msg, args...)
}

// ErrorContext logs an error message with context (includes request_id if present).
func ErrorContext(ctx context.Context, msg string, args ...any) {
	FromContext(ctx).ErrorContext(ctx, msg, args...)
}
