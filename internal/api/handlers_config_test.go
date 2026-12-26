package api_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

func TestHandleConfigVersion(t *testing.T) {
	// Create temp config
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	// Use testutil for consistent test configuration
	cfg := testutil.NewConfigBuilder().Build()
	if err := cfg.Save(configPath); err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Create server with minimal setup
	s := &api.Server{}
	s.InitServices()
	s.SetConfig(cfg)
	s.SetConfigPath(configPath)

	// Test GET /api/config/version
	req := httptest.NewRequest(http.MethodGet, "/api/v1/config/version", http.NoBody)
	w := httptest.NewRecorder()
	s.HandleConfigVersion(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("HandleConfigVersion() status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp api.ConfigVersionResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.Current != config.ConfigVersion {
		t.Errorf("Current version = %d, want %d", resp.Current, config.ConfigVersion)
	}
	if resp.Latest != config.ConfigVersion {
		t.Errorf("Latest version = %d, want %d", resp.Latest, config.ConfigVersion)
	}
	if resp.NeedsMigration {
		t.Error("NeedsMigration should be false for current version")
	}
}

func TestHandleConfigBackups(t *testing.T) {
	// Create temp config
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	// Use testutil for consistent test configuration
	cfg := testutil.NewConfigBuilder().Build()
	if err := cfg.Save(configPath); err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Create a backup first
	backupMgr := config.NewBackupManager(configPath, tmpDir, 10)
	if _, err := backupMgr.CreateBackup(); err != nil {
		t.Fatalf("Failed to create backup: %v", err)
	}

	s := &api.Server{}
	s.InitServices()
	s.SetConfig(cfg)
	s.SetConfigPath(configPath)

	// Test GET /api/config/backups
	req := httptest.NewRequest(http.MethodGet, "/api/v1/config/backups", http.NoBody)
	w := httptest.NewRecorder()
	s.HandleConfigBackups(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("HandleConfigBackups() status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp api.BackupListResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if len(resp.Backups) == 0 {
		t.Error("Expected at least one backup")
	}
}

func TestHandleConfigBackupCreate(t *testing.T) {
	// Create temp config
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	// Use testutil for consistent test configuration
	cfg := testutil.NewConfigBuilder().Build()
	if err := cfg.Save(configPath); err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	s := &api.Server{}
	s.InitServices()
	s.SetConfig(cfg)
	s.SetConfigPath(configPath)

	// Test POST /api/config/backup
	req := httptest.NewRequest(http.MethodPost, "/api/v1/config/backup", http.NoBody)
	w := httptest.NewRecorder()
	s.HandleConfigBackupCreate(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("HandleConfigBackupCreate() status = %d, want %d; body: %s",
			w.Code, http.StatusCreated, w.Body.String())
	}

	var backup config.BackupInfo
	if err := json.NewDecoder(w.Body).Decode(&backup); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if backup.Name == "" {
		t.Error("Backup name should not be empty")
	}

	// Verify backup file exists
	if _, err := os.Stat(backup.Path); os.IsNotExist(err) {
		t.Error("Backup file should exist")
	}
}

func TestHandleConfigRestore(t *testing.T) {
	// Create temp config
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	// Use testutil for consistent test configuration
	cfg := testutil.NewConfigBuilder().
		WithPort(8080).
		Build()
	if err := cfg.Save(configPath); err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Create a backup
	backupMgr := config.NewBackupManager(configPath, tmpDir, 10)
	backup, err := backupMgr.CreateBackup()
	if err != nil {
		t.Fatalf("Failed to create backup: %v", err)
	}

	// Modify config
	cfg.Server.Port = 9999
	if saveErr := cfg.Save(configPath); saveErr != nil {
		t.Fatalf("Failed to save modified config: %v", saveErr)
	}

	s := &api.Server{}
	s.InitServices()
	s.SetConfig(cfg)
	s.SetConfigPath(configPath)

	// Test POST /api/config/restore
	reqBody := api.RestoreRequest{BackupName: backup.Name}
	body, _ := json.Marshal(reqBody)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/config/restore", bytes.NewReader(body))
	w := httptest.NewRecorder()
	s.HandleConfigRestore(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("HandleConfigRestore() status = %d, want %d; body: %s",
			w.Code, http.StatusOK, w.Body.String())
	}

	assertBackupAck(t, w.Body.Bytes(), "restored", backup.Name)

	// Verify config was restored
	if s.GetConfig().Server.Port != 8080 {
		t.Errorf("Config port = %d, want 8080 (restored value)", s.GetConfig().Server.Port)
	}
}

func TestHandleConfigBackupDelete(t *testing.T) {
	// Create temp config
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")
	// Use testutil for consistent test configuration
	cfg := testutil.NewConfigBuilder().Build()
	if err := cfg.Save(configPath); err != nil {
		t.Fatalf("Failed to save config: %v", err)
	}

	// Create a backup
	backupMgr := config.NewBackupManager(configPath, tmpDir, 10)
	backup, err := backupMgr.CreateBackup()
	if err != nil {
		t.Fatalf("Failed to create backup: %v", err)
	}

	s := &api.Server{}
	s.InitServices()
	s.SetConfig(cfg)
	s.SetConfigPath(configPath)

	// Test DELETE /api/config/backup/delete?name=...
	req := httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/config/backup/delete?name="+backup.Name,
		http.NoBody,
	)
	w := httptest.NewRecorder()
	s.HandleConfigBackupDelete(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("HandleConfigBackupDelete() status = %d, want %d; body: %s",
			w.Code, http.StatusOK, w.Body.String())
	}
	assertBackupAck(t, w.Body.Bytes(), "deleted", backup.Name)

	// Verify backup was deleted
	if _, statErr := os.Stat(backup.Path); !os.IsNotExist(statErr) {
		t.Error("Backup file should be deleted")
	}
}

func TestHandleConfigRestore_MissingBackupName(t *testing.T) {
	// Use testutil for consistent test configuration
	s := &api.Server{}
	s.InitServices()
	s.SetConfig(testutil.NewConfigBuilder().Build())
	s.SetConfigPath(filepath.Join(t.TempDir(), "config.json"))

	body, _ := json.Marshal(api.RestoreRequest{BackupName: ""})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/config/restore", bytes.NewReader(body))
	w := httptest.NewRecorder()
	s.HandleConfigRestore(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("HandleConfigRestore() status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

// assertBackupAck pins the restore and delete acknowledgement body.
func assertBackupAck(t *testing.T, body []byte, status, name string) {
	t.Helper()
	var got map[string]string
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("response is not a flat JSON object: %v: %s", err, body)
	}
	if want := map[string]string{"status": status, "backup": name}; !maps.Equal(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
}
