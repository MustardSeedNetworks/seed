package api

import (
	"errors"
	"net/http"
	"path/filepath"
	"regexp"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/config/backups"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ============================================================================
// Config Backup/Restore Handlers (implements #494)
// ============================================================================

// ConfigVersionResponse contains config version information.
type ConfigVersionResponse struct {
	Current        int  `json:"current"`
	Latest         int  `json:"latest"`
	NeedsMigration bool `json:"needsMigration"`
}

// BackupListResponse contains a list of config backups.
type BackupListResponse struct {
	Backups []config.BackupInfo `json:"backups"`
}

// RestoreRequest contains the backup name to restore from.
type RestoreRequest struct {
	BackupName string `json:"backupName"`
}

// ConfigBackupResponse acknowledges a restore or delete and names the backup.
type ConfigBackupResponse struct {
	Status string `json:"status" jsonschema:"enum=restored,enum=deleted"`
	Backup string `json:"backup"`
}

// handleConfigBackups handles GET /api/config/backups - list all backups.
func (s *Server) handleConfigBackups(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	backupList, err := s.configBackups.List()
	if err != nil {
		writeErr(w, r, osErr(r, err, "errors.config.failedToListBackups"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, BackupListResponse{Backups: backupList})
}

// handleConfigBackupCreate handles POST /api/config/backup - create a new backup.
func (s *Server) handleConfigBackupCreate(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	backup, err := s.configBackups.Create()
	if err != nil {
		writeErr(w, r, osErr(r, err, "errors.config.failedToCreateBackup"))
		return
	}

	// Security audit log: config backup created (fixes #697)
	clientIP := s.proxies.ClientIP(r)
	logger.InfoContext(r.Context(), "Configuration backup created",
		"client_ip", clientIP,
		"backup_name", backup.Name,
		"event", "config.backup.create")

	apierr.WriteJSON(w, r, logger, http.StatusCreated, backup)
}

// handleConfigRestore handles POST /api/config/restore - restore from a backup.
func (s *Server) handleConfigRestore(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	var req RestoreRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	if req.BackupName == "" {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.config.backupNameRequired",
			"errors.config.backupNameRequiredHint").WithField("backupName"))
		return
	}

	before := s.configSnapshot()
	err := s.configBackups.Restore(req.BackupName)
	// A failed reload has already replaced the file the next start reads.
	if err == nil || errors.Is(err, backups.ErrReloadFailed) {
		s.recordRestore(r, req.BackupName, before, err == nil)
	}
	if errors.Is(err, fileformat.ErrNewer) && errors.Is(err, backups.ErrRestoreFailed) {
		writeErr(w, r, localErr(r, apierr.Conflict, "errors.config.backupNewer", "errors.config.backupNewerHint").
			WithField("backupName"))
		return
	}
	if err != nil {
		msgKey := "errors.config.failedToRestoreBackup"
		if errors.Is(err, backups.ErrReloadFailed) {
			msgKey = "errors.config.failedToReloadAfterRestore"
		}
		writeErr(w, r, osErr(r, err, msgKey))
		return
	}

	// Security audit log: config restored from backup (fixes #697)
	clientIP := s.proxies.ClientIP(r)
	logger.InfoContext(r.Context(), "Configuration restored from backup",
		"client_ip", clientIP,
		"backup_name", req.BackupName,
		"event", "config.backup.restore")

	apierr.WriteJSON(
		w, r,
		logger,
		http.StatusOK,
		ConfigBackupResponse{Status: "restored", Backup: req.BackupName},
	)
}

// RestoreAudit is one side of a restore in the audit log. ChangedSections
// names the top-level parts of the configuration that differ, without values:
// some hold secrets.
type RestoreAudit struct {
	SSO             SSOSettingsResponse `json:"sso"`
	Applied         bool                `json:"applied"`
	ChangedSections []string            `json:"changedSections,omitempty"`
}

func (s *Server) configSnapshot() *config.Config {
	s.config.RLock()
	defer s.config.RUnlock()
	return s.config.Clone()
}

// recordRestore puts the restored sign-on providers into use, as saving them
// does, and writes what the restore changed to the audit log.
func (s *Server) recordRestore(r *http.Request, backup string, before *config.Config, applied bool) {
	after := s.configSnapshot()
	was, now := before.Auth.SSO.Providers, after.Auth.SSO.Providers
	if applied {
		s.initSSOProviders()
		s.endChangedAdmissions(r, was, now)
	}
	recordSettingsAudit(s, r, auditConfigRestored, backup,
		RestoreAudit{SSO: ssoSettingsResponse(was), Applied: false},
		RestoreAudit{SSO: ssoSettingsResponse(now), Applied: applied, ChangedSections: before.ChangedSections(after)},
		s.credentialChanges(before.StoredCredentials(), after.StoredCredentials())...)
}

// handleConfigBackupDelete handles DELETE /api/config/backup - delete a backup.
func (s *Server) handleConfigBackupDelete(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	backupName := r.URL.Query().Get("name")
	if backupName == "" {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.config.nameParamRequired",
			"errors.config.nameParamRequiredHint").WithField("name"))
		return
	}

	// Prevent path traversal attacks (fixes #683)
	// Only allow alphanumeric, dash, underscore, and dot characters
	if !regexp.MustCompile(`^[a-zA-Z0-9._-]+$`).MatchString(backupName) {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.config.invalidBackupName",
			"errors.config.invalidBackupNameHint").WithField("name"))
		return
	}
	// Strip any directory components as additional safety measure
	backupName = filepath.Base(backupName)

	if err := s.configBackups.Delete(backupName); err != nil {
		writeErr(w, r, osErr(r, err, "errors.config.failedToDeleteBackup"))
		return
	}

	// Security audit log: config backup deleted (fixes #697)
	clientIP := s.proxies.ClientIP(r)
	logger.InfoContext(r.Context(), "Configuration backup deleted",
		"client_ip", clientIP,
		"backup_name", backupName,
		"event", "config.backup.delete")

	apierr.WriteJSON(
		w, r,
		logger,
		http.StatusOK,
		ConfigBackupResponse{Status: "deleted", Backup: backupName},
	)
}

// handleConfigVersion handles GET /api/config/version - get config version info.
func (s *Server) handleConfigVersion(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	current, latest := s.configBackups.Version()
	resp := ConfigVersionResponse{
		Current:        current,
		Latest:         latest,
		NeedsMigration: current < latest,
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}
