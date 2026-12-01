package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"time"
)

type masterTOTPEnrollRequest struct {
	AdminSessionID  string `json:"admin_session_id"`
	CurrentPassword string `json:"current_password"`
}

type masterTOTPVerifyRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	Code           string `json:"code"`
}

type masterPasswordChangeRequest struct {
	AdminSessionID  string `json:"admin_session_id"`
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type masterPasswordResetRequest struct {
	AdminID     string `json:"admin_id"`
	Code        string `json:"code"`
	NewPassword string `json:"new_password"`
}

func (s *Server) masterSecurityStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.requireAdmin(r.Context(), r.Header.Get("X-Admin-Session")); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	var enabled bool
	if err := s.pool.QueryRow(r.Context(), `
		SELECT totp_enabled FROM master_security_settings WHERE singleton = true
	`).Scan(&enabled); err != nil {
		http.Error(w, "Master security settings are unavailable", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"totp_enabled": enabled})
}

func (s *Server) enrollMasterTOTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request masterTOTPEnrollRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	var adminID string
	if err := s.adminSessionWithPassword(r.Context(), request.AdminSessionID, request.CurrentPassword, &adminID); err != nil {
		http.Error(w, "administrator password confirmation failed", http.StatusUnauthorized)
		return
	}
	var enabled bool
	if err := s.pool.QueryRow(r.Context(), `
		SELECT totp_enabled FROM master_security_settings WHERE singleton = true
	`).Scan(&enabled); err != nil {
		http.Error(w, "Master security settings are unavailable", http.StatusInternalServerError)
		return
	}
	if enabled {
		http.Error(w, "Authenticator is already configured", http.StatusConflict)
		return
	}
	secret, err := generateTOTPSecret()
	if err != nil {
		http.Error(w, "Unable to generate authenticator setup", http.StatusInternalServerError)
		return
	}
	key, err := loadMasterTOTPKey()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	ciphertext, err := encryptTOTPSecret(secret, key)
	if err != nil {
		http.Error(w, "Unable to protect authenticator setup", http.StatusInternalServerError)
		return
	}
	if _, err := s.pool.Exec(r.Context(), `
		UPDATE master_security_settings
		SET totp_secret_ciphertext = $1, totp_enabled = false,
			failed_totp_attempts = 0, totp_locked_until = NULL
		WHERE singleton = true
	`, ciphertext); err != nil {
		http.Error(w, "Unable to save authenticator setup", http.StatusInternalServerError)
		return
	}
	issuer := "Lab Management Master"
	label := url.PathEscape(issuer + ":" + adminID)
	uri := fmt.Sprintf("otpauth://totp/%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		label, secret, url.QueryEscape(issuer))
	if _, err := s.pool.Exec(r.Context(), `
		INSERT INTO master_security_events (actor_user_id, event_type, details)
		VALUES ($1::uuid, 'authenticator_setup_started', '{}'::jsonb)
	`, adminID); err != nil {
		http.Error(w, "Unable to record authenticator setup", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "otpauth_uri": uri})
}

func (s *Server) verifyMasterTOTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request masterTOTPVerifyRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	var adminID string
	if err := s.adminSessionWithPassword(r.Context(), request.AdminSessionID, "", &adminID); err != nil {
		http.Error(w, "administrator authentication required", http.StatusUnauthorized)
		return
	}
	secret, err := s.pendingTOTPSecret(r.Context())
	if err != nil {
		http.Error(w, "Authenticator setup is unavailable or already complete", http.StatusConflict)
		return
	}
	if !verifyTOTPCode(secret, request.Code, time.Now()) {
		http.Error(w, "Invalid authenticator code", http.StatusUnauthorized)
		return
	}
	if _, err := s.pool.Exec(r.Context(), `
		UPDATE master_security_settings
		SET totp_enabled = true, failed_totp_attempts = 0, totp_locked_until = NULL
		WHERE singleton = true AND totp_secret_ciphertext IS NOT NULL AND totp_enabled = false
	`); err != nil {
		http.Error(w, "Unable to activate authenticator", http.StatusInternalServerError)
		return
	}
	if _, err := s.pool.Exec(r.Context(), `
		INSERT INTO master_security_events (actor_user_id, event_type, details)
		VALUES ($1::uuid, 'authenticator_enabled', '{}'::jsonb)
	`, adminID); err != nil {
		http.Error(w, "Unable to record authenticator activation", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "enabled"})
}

func (s *Server) changeMasterPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request masterPasswordChangeRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if err := validateMasterPassword(request.NewPassword); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var adminID string
	if err := s.adminSessionWithPassword(r.Context(), request.AdminSessionID, request.CurrentPassword, &adminID); err != nil {
		http.Error(w, "administrator password confirmation failed", http.StatusUnauthorized)
		return
	}
	if _, err := s.pool.Exec(r.Context(), `
		UPDATE users SET password_hash = crypt($1, gen_salt('bf')), updated_at = now()
		WHERE id = $2::uuid AND role = 'admin' AND active = true
	`, request.NewPassword, adminID); err != nil {
		http.Error(w, "Unable to change Master password", http.StatusInternalServerError)
		return
	}
	if _, err := s.pool.Exec(r.Context(), `
		INSERT INTO master_security_events (actor_user_id, event_type, details)
		VALUES ($1::uuid, 'master_password_changed', '{}'::jsonb)
	`, adminID); err != nil {
		http.Error(w, "Password changed, but audit event could not be recorded", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "changed"})
}

func (s *Server) resetMasterPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request masterPasswordResetRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.AdminID == "" || request.Code == "" {
		http.Error(w, "Master ID and authenticator code are required", http.StatusBadRequest)
		return
	}
	if err := validateMasterPassword(request.NewPassword); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	key, err := loadMasterTOTPKey()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	tx, err := s.pool.Begin(r.Context())
	if err != nil {
		http.Error(w, "Unable to start credential reset", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(r.Context())
	var adminID string
	if err := tx.QueryRow(r.Context(), `
		SELECT id::text FROM users
		WHERE student_id = $1 AND role = 'admin' AND active = true
	`, request.AdminID).Scan(&adminID); err != nil {
		http.Error(w, "Invalid Master credentials", http.StatusUnauthorized)
		return
	}
	var ciphertext []byte
	var enabled bool
	var attempts int
	var lockedUntil *time.Time
	if err := tx.QueryRow(r.Context(), `
		SELECT totp_secret_ciphertext, totp_enabled, failed_totp_attempts, totp_locked_until
		FROM master_security_settings WHERE singleton = true FOR UPDATE
	`).Scan(&ciphertext, &enabled, &attempts, &lockedUntil); err != nil || !enabled {
		http.Error(w, "Authenticator is not configured; use local Windows Administrator recovery on the Master PC", http.StatusServiceUnavailable)
		return
	}
	if lockedUntil != nil && time.Now().Before(*lockedUntil) {
		http.Error(w, "Authenticator reset is temporarily locked after failed attempts", http.StatusTooManyRequests)
		return
	}
	secret, err := decryptTOTPSecret(ciphertext, key)
	if err != nil {
		http.Error(w, "Authenticator secret cannot be decrypted; use local Windows Administrator recovery on the Master PC", http.StatusServiceUnavailable)
		return
	}
	if !verifyTOTPCode(secret, request.Code, time.Now()) {
		attempts++
		if attempts >= 5 {
			_, err = tx.Exec(r.Context(), `
				UPDATE master_security_settings
				SET failed_totp_attempts = 0, totp_locked_until = now() + interval '15 minutes'
				WHERE singleton = true
			`)
		} else {
			_, err = tx.Exec(r.Context(), `
				UPDATE master_security_settings SET failed_totp_attempts = $1
				WHERE singleton = true
			`, attempts)
		}
		if err != nil {
			http.Error(w, "Unable to record authenticator attempt", http.StatusInternalServerError)
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			http.Error(w, "Unable to record authenticator attempt", http.StatusInternalServerError)
			return
		}
		http.Error(w, "Invalid authenticator code", http.StatusUnauthorized)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE users SET password_hash = crypt($1, gen_salt('bf')), updated_at = now()
		WHERE id = $2::uuid AND role = 'admin' AND active = true
	`, request.NewPassword, adminID); err != nil {
		http.Error(w, "Unable to reset Master password", http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE sessions SET active = false, logout_at = now()
		WHERE user_id = $1::uuid AND active = true
	`, adminID); err != nil {
		http.Error(w, "Unable to revoke existing Master sessions", http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE master_security_settings
		SET failed_totp_attempts = 0, totp_locked_until = NULL
		WHERE singleton = true
	`); err != nil {
		http.Error(w, "Unable to reset authenticator attempt counters", http.StatusInternalServerError)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		INSERT INTO master_security_events (actor_user_id, event_type, details)
		VALUES ($1::uuid, 'master_password_reset', '{}'::jsonb)
	`, adminID); err != nil {
		http.Error(w, "Unable to record Master password reset", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		http.Error(w, "Unable to complete Master password reset", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reset"})
}

func (s *Server) adminSessionWithPassword(ctx context.Context, sessionID, password string, adminID *string) error {
	if sessionID == "" {
		return errors.New("administrator session required")
	}
	query := `
		SELECT u.id::text FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.id = $1::uuid AND s.active = true AND u.role = 'admin' AND u.active = true
	`
	args := []any{sessionID}
	if password != "" {
		query += ` AND u.password_hash = crypt($2, u.password_hash)`
		args = append(args, password)
	}
	return s.pool.QueryRow(ctx, query, args...).Scan(adminID)
}

func (s *Server) pendingTOTPSecret(ctx context.Context) (string, error) {
	key, err := loadMasterTOTPKey()
	if err != nil {
		return "", err
	}
	var ciphertext []byte
	var enabled bool
	if err := s.pool.QueryRow(ctx, `
		SELECT totp_secret_ciphertext, totp_enabled FROM master_security_settings
		WHERE singleton = true
	`).Scan(&ciphertext, &enabled); err != nil || enabled || len(ciphertext) == 0 {
		return "", errors.New("no pending authenticator setup")
	}
	return decryptTOTPSecret(ciphertext, key)
}

func loadMasterTOTPKey() ([]byte, error) {
	path := os.Getenv("MASTER_TOTP_KEY_FILE")
	if path == "" {
		return nil, errors.New("Master authenticator encryption key is not configured")
	}
	key, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read Master authenticator encryption key: %w", err)
	}
	if len(key) != 32 {
		return nil, errors.New("Master authenticator encryption key must contain exactly 32 bytes")
	}
	return key, nil
}

func validateMasterPassword(password string) error {
	if len(password) < 12 {
		return errors.New("Master password must be at least 12 characters")
	}
	return nil
}
