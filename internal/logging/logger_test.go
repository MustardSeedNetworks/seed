package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/testutil/accesstest"
)

func TestDefaultLoggingConfig(t *testing.T) {
	cfg := logging.DefaultLoggingConfig()

	if cfg.Level != "info" {
		t.Errorf("expected level 'info', got %q", cfg.Level)
	}
	if cfg.Format != "json" {
		t.Errorf("expected format 'json', got %q", cfg.Format)
	}
	if cfg.AddSource {
		t.Error("expected AddSource to be false")
	}
	if cfg.File != "" {
		t.Errorf("expected empty file path, got %q", cfg.File)
	}
	if cfg.MaxSize != 100 {
		t.Errorf("expected MaxSize 100, got %d", cfg.MaxSize)
	}
	if cfg.MaxBackups != 5 {
		t.Errorf("expected MaxBackups 5, got %d", cfg.MaxBackups)
	}
	if cfg.MaxAge != 30 {
		t.Errorf("expected MaxAge 30, got %d", cfg.MaxAge)
	}
	if !cfg.Compress {
		t.Error("expected Compress to be true")
	}
}

// An unknown level or format is refused, not silently read as info or text.
func TestInitLoggerRejectsUnknownLevelAndFormat(t *testing.T) {
	defer logging.ExportClearGlobalLogger()
	for _, cfg := range []*logging.LoggingConfig{
		{Level: "verbose", Format: "json", Writer: &bytes.Buffer{}},
		{Level: "info", Format: "xml", Writer: &bytes.Buffer{}},
	} {
		if err := logging.InitLogger(cfg); err == nil {
			t.Errorf("InitLogger(level=%q format=%q) accepted it", cfg.Level, cfg.Format)
		}
	}
}

// The UI log stream sits inside the redactor: a secret reaches neither the
// sink nor the stream.
func TestStreamedLogsAreRedacted(t *testing.T) {
	defer logging.ExportClearGlobalLogger()
	var sink bytes.Buffer
	b := logging.NewLogBroadcaster(8)
	defer b.Stop()
	cfg := &logging.LoggingConfig{Level: "info", Format: "json", Writer: &sink}
	if err := logging.InitLoggerWithBroadcaster(cfg, b); err != nil {
		t.Fatal(err)
	}
	logging.Info("login failed password=stream-secret", "token", "stream-secret", "user", "alice")

	recent := b.GetRecentLogs(1)
	if len(recent) != 1 {
		t.Fatalf("broadcaster holds %d entries, want 1", len(recent))
	}
	streamed, err := json.Marshal(recent[0])
	if err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"stream": string(streamed), "sink": sink.String()} {
		if strings.Contains(out, "stream-secret") {
			t.Errorf("%s carries the secret: %s", name, out)
		}
		if !strings.Contains(out, "alice") {
			t.Errorf("%s lost a plain value: %s", name, out)
		}
	}
}

func TestInitLogger(t *testing.T) {
	// Reset global logger after test
	defer logging.ExportClearGlobalLogger()

	t.Run("nil config uses defaults", func(t *testing.T) {
		err := logging.InitLogger(nil)
		if err != nil {
			t.Errorf("InitLogger(nil) returned error: %v", err)
		}

		logger := logging.GetLogger()
		if logger == nil {
			t.Error("GetLogger() returned nil after InitLogger(nil)")
		}
	})

	t.Run("text format", func(t *testing.T) {
		cfg := &logging.LoggingConfig{
			Level:  "debug",
			Format: "text",
		}
		err := logging.InitLogger(cfg)
		if err != nil {
			t.Errorf("InitLogger() returned error: %v", err)
		}
	})

	t.Run("json format", func(t *testing.T) {
		cfg := &logging.LoggingConfig{
			Level:  "info",
			Format: "json",
		}
		err := logging.InitLogger(cfg)
		if err != nil {
			t.Errorf("InitLogger() returned error: %v", err)
		}
	})

	t.Run("with file output", func(t *testing.T) {
		logFile := filepath.Join(accesstest.LeftOpen(t), "test.log")

		cfg := &logging.LoggingConfig{
			Level:      "info",
			Format:     "text",
			File:       logFile,
			MaxSize:    1,
			MaxBackups: 1,
			MaxAge:     1,
			Compress:   false,
		}
		err := logging.InitLogger(cfg)
		if err != nil {
			t.Errorf("InitLogger() returned error: %v", err)
		}

		// Write a log message
		logging.Info("test log message")

		// Verify file exists (may take a moment for buffer to flush)
		// Note: We can't reliably verify file contents in unit tests due to buffering
	})

	t.Run("with AddSource", func(t *testing.T) {
		cfg := &logging.LoggingConfig{
			Level:     "debug",
			Format:    "text",
			AddSource: true,
		}
		err := logging.InitLogger(cfg)
		if err != nil {
			t.Errorf("InitLogger() returned error: %v", err)
		}
	})
}

func TestGetLogger(t *testing.T) {
	// Reset global logger
	logging.ExportClearGlobalLogger()

	t.Run("returns default when not initialized", func(t *testing.T) {
		logger := logging.GetLogger()
		if logger == nil {
			t.Error("GetLogger() returned nil when not initialized")
		}
		// Should return slog.Default()
	})

	t.Run("returns global logger after init", func(t *testing.T) {
		err := logging.InitLogger(nil)
		if err != nil {
			t.Fatalf("InitLogger() failed: %v", err)
		}

		logger := logging.GetLogger()
		if logger == nil {
			t.Error("GetLogger() returned nil after InitLogger()")
		}
	})

	// Reset global logger after test
	logging.ExportClearGlobalLogger()
}

func TestRequestIDFromContext(t *testing.T) {
	t.Run("returns empty string for background context", func(t *testing.T) {
		ctx := context.Background()
		result := logging.RequestIDFromContext(ctx)
		if result != "" {
			t.Errorf("RequestIDFromContext(background) = %q, want empty string", result)
		}
	})

	t.Run("returns the ID the Registrar assigned", func(t *testing.T) {
		ctx, expectedID := logging.ContextWithRequestID(context.Background(), t)
		result := logging.RequestIDFromContext(ctx)
		if result != expectedID {
			t.Errorf("RequestIDFromContext() = %q, want %q", result, expectedID)
		}
	})
}

func TestFromContext(t *testing.T) {
	// Initialize logger for tests
	err := logging.InitLogger(nil)
	if err != nil {
		t.Fatalf("InitLogger() failed: %v", err)
	}

	t.Run("returns logger without request_id when not in context", func(t *testing.T) {
		ctx := context.Background()
		logger := logging.FromContext(ctx)
		if logger == nil {
			t.Error("FromContext() returned nil")
		}
	})

	t.Run("returns logger with request_id when in context", func(t *testing.T) {
		ctx, _ := logging.ContextWithRequestID(context.Background(), t)
		logger := logging.FromContext(ctx)
		if logger == nil {
			t.Error("FromContext() returned nil")
		}
		// Logger should have request_id attribute, but we can't easily verify
		// without capturing output
	})

	// Reset global logger after test
	logging.ExportClearGlobalLogger()
}

func TestConvenienceLogFunctions(t *testing.T) {
	// Capture output to verify logging
	var buf bytes.Buffer

	// Initialize logger with custom writer
	err := logging.InitLogger(&logging.LoggingConfig{
		Level:  "debug",
		Format: "text",
		Writer: &buf,
	})
	if err != nil {
		t.Fatalf("InitLogger() failed: %v", err)
	}

	// Test all convenience functions
	logging.Debug("debug message", "key", "value")
	logging.Info("info message", "key", "value")
	logging.Warn("warn message", "key", "value")
	logging.Error("error message", "key", "value")

	output := buf.String()

	// Verify log levels appear
	if !strings.Contains(output, "DEBUG") && !strings.Contains(output, "debug") {
		t.Error("Debug() did not log at debug level")
	}
	if !strings.Contains(output, "INFO") && !strings.Contains(output, "info") {
		t.Error("Info() did not log at info level")
	}
	if !strings.Contains(output, "WARN") && !strings.Contains(output, "warn") {
		t.Error("Warn() did not log at warn level")
	}
	if !strings.Contains(output, "ERROR") && !strings.Contains(output, "error") {
		t.Error("Error() did not log at error level")
	}

	// Reset global logger
	logging.ExportClearGlobalLogger()
}

func TestContextLogFunctions(t *testing.T) {
	// Capture output to verify logging
	var buf bytes.Buffer

	// Initialize logger with custom writer
	err := logging.InitLogger(&logging.LoggingConfig{
		Level:  "debug",
		Format: "text",
		Writer: &buf,
	})
	if err != nil {
		t.Fatalf("InitLogger() failed: %v", err)
	}

	ctx, requestID := logging.ContextWithRequestID(context.Background(), t)

	// Test all context convenience functions
	logging.DebugContext(ctx, "debug with context", "key", "value")
	logging.InfoContext(ctx, "info with context", "key", "value")
	logging.WarnContext(ctx, "warn with context", "key", "value")
	logging.ErrorContext(ctx, "error with context", "key", "value")

	output := buf.String()

	// Verify request_id appears in output
	if !strings.Contains(output, requestID) {
		t.Error("Context log functions did not include request_id")
	}

	// Reset global logger
	logging.ExportClearGlobalLogger()
}

func TestConcurrentLoggerAccess(t *testing.T) {
	// Reset and initialize logger
	logging.ExportClearGlobalLogger()

	err := logging.InitLogger(nil)
	if err != nil {
		t.Fatalf("InitLogger() failed: %v", err)
	}

	// Test concurrent reads
	done := make(chan bool, 10)
	for range 10 {
		go func() {
			logger := logging.GetLogger()
			if logger == nil {
				t.Error("GetLogger() returned nil during concurrent access")
			}
			done <- true
		}()
	}

	// Wait for all goroutines
	for range 10 {
		<-done
	}

	// Reset global logger
	logging.ExportClearGlobalLogger()
}

func TestWithUserID(t *testing.T) {
	tests := []struct {
		name   string
		userID string
	}{
		{"empty string", ""},
		{"simple ID", "user123"},
		{"UUID format", "550e8400-e29b-41d4-a716-446655440000"},
		{"email format", "user@example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			newCtx := logging.WithUserID(ctx, tt.userID)

			// Verify the context is different for non-empty IDs
			if tt.userID != "" && ctx == newCtx {
				t.Error("WithUserID returned same context")
			}

			// Verify the user ID can be retrieved
			result := logging.UserIDFromContext(newCtx)
			if result != tt.userID {
				t.Errorf("UserIDFromContext() = %q, want %q", result, tt.userID)
			}
		})
	}
}

func TestUserIDFromContext(t *testing.T) {
	t.Run("returns empty string for background context", func(t *testing.T) {
		ctx := context.Background()
		result := logging.UserIDFromContext(ctx)
		if result != "" {
			t.Errorf("UserIDFromContext(background) = %q, want empty string", result)
		}
	})

	t.Run("returns empty string for context with wrong type", func(t *testing.T) {
		// Create context with wrong value type
		ctx := context.WithValue(context.Background(), logging.ExportUserIDKeyValue(), 12345)
		result := logging.UserIDFromContext(ctx)
		if result != "" {
			t.Errorf("UserIDFromContext(wrong type) = %q, want empty string", result)
		}
	})

	t.Run("returns user ID from context", func(t *testing.T) {
		expectedID := "test-user-id"
		ctx := logging.WithUserID(context.Background(), expectedID)
		result := logging.UserIDFromContext(ctx)
		if result != expectedID {
			t.Errorf("UserIDFromContext() = %q, want %q", result, expectedID)
		}
	})
}

func TestFromContextWithUserID(t *testing.T) {
	// Initialize logger for tests
	var buf bytes.Buffer
	err := logging.InitLogger(&logging.LoggingConfig{
		Level:  "debug",
		Format: "text",
		Writer: &buf,
	})
	if err != nil {
		t.Fatalf("InitLogger() failed: %v", err)
	}

	ctx := logging.WithUserID(context.Background(), "user-456")
	logger := logging.FromContext(ctx)
	if logger == nil {
		t.Error("FromContext() returned nil")
	}

	// Log something to verify user_id is included
	logger.Info("test with user id")
	output := buf.String()
	if !strings.Contains(output, "user-456") {
		t.Error("Log output should contain user_id")
	}

	// Reset global logger
	logging.ExportClearGlobalLogger()
}

func TestFromContextWithBothIDs(t *testing.T) {
	// Initialize logger for tests
	var buf bytes.Buffer
	err := logging.InitLogger(&logging.LoggingConfig{
		Level:  "debug",
		Format: "text",
		Writer: &buf,
	})
	if err != nil {
		t.Fatalf("InitLogger() failed: %v", err)
	}

	ctx, requestID := logging.ContextWithRequestID(context.Background(), t)
	ctx = logging.WithUserID(ctx, "user-123")

	logger := logging.FromContext(ctx)
	logger.Info("test with both IDs")

	output := buf.String()
	if !strings.Contains(output, requestID) {
		t.Error("Log output should contain request_id")
	}
	if !strings.Contains(output, "user-123") {
		t.Error("Log output should contain user_id")
	}

	// Reset global logger
	logging.ExportClearGlobalLogger()
}

func TestInitLoggerWithCustomWriter(t *testing.T) {
	// Test that custom writer works
	var buf bytes.Buffer
	cfg := &logging.LoggingConfig{
		Level:  "debug",
		Format: "json",
		Writer: &buf,
	}

	err := logging.InitLogger(cfg)
	if err != nil {
		t.Fatalf("InitLogger() error = %v", err)
	}

	logging.Info("test message", "key", "value")

	output := buf.String()
	if output == "" {
		t.Error("Custom writer should have received log output")
	}
	if !strings.Contains(output, "test message") {
		t.Error("Output should contain message")
	}

	logging.ExportClearGlobalLogger()
}

// The cases seed's own redactor removed, before the move to roots
// pkg/redact. The shared redactor plus seed's extra names must remove them
// all.
func TestRedactsWhatSeedsOwnCopyDid(t *testing.T) {
	defer logging.ExportClearGlobalLogger()
	const removed = "removed-value"
	for _, tc := range []struct {
		name string
		log  func()
	}{
		{"password in a message", func() { logging.Info("login failed with password=" + removed) }},
		{"oauth assignment", func() { logging.Info("callback oauth=" + removed) }},
		{"client id assignment", func() { logging.Info("client_id=" + removed) }},
		{"bearer", func() { logging.Info("Authorization: Bearer " + removed) }},
		{"basic credential", func() { logging.Info("Basic cmVtb3ZlZDp2YWx1ZQ==") }},
		{"email", func() { logging.Info("email=" + removed + "@example.com") }},
		{"auth attribute", func() { logging.Info("x", "author", removed) }},
		{"session attribute", func() { logging.Info("x", "session_id", removed) }},
		{"jwt attribute", func() { logging.Info("x", "jwt_secret", removed) }},
		{"cookie attribute", func() { logging.Info("x", "cookie", removed) }},
		{"key field in a map", func() { logging.Info("x", "fields", map[string]any{"key_id": removed}) }},
		{"auth field in a map", func() { logging.Info("x", "fields", map[string]any{"oauth_provider": removed}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			cfg := &logging.LoggingConfig{Level: "info", Format: "json", Writer: &buf}
			if err := logging.InitLogger(cfg); err != nil {
				t.Fatal(err)
			}
			tc.log()
			if strings.Contains(buf.String(), removed) || strings.Contains(buf.String(), "cmVtb3ZlZDp2YWx1ZQ") {
				t.Errorf("logged %s", buf.String())
			}
		})
	}
}
