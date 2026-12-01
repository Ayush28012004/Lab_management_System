package httpapi

import (
	"encoding/json"
	"net/http"
)

type createToolRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	DisplayName    string `json:"display_name"`
	LaunchCommand  string `json:"launch_command"`
	InstallCommand string `json:"install_command"`
}

type toggleToolRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	ToolID         string `json:"tool_id"`
}

type deleteToolRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	ToolID         string `json:"tool_id"`
}

func (s *Server) toolsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listToolsHTTP(w, r)
	case http.MethodPost:
		s.createToolHTTP(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) listToolsHTTP(w http.ResponseWriter, r *http.Request) {
	if err := s.requireAdmin(r.Context(), r.Header.Get("X-Admin-Session")); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT id::text, display_name, launch_command, install_command, activated
		FROM tools ORDER BY display_name
	`)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	result := make([]map[string]any, 0)
	for rows.Next() {
		var id, displayName, launchCommand, installCommand string
		var activated bool
		if err := rows.Scan(&id, &displayName, &launchCommand, &installCommand, &activated); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		result = append(result, map[string]any{
			"id":              id,
			"display_name":    displayName,
			"launch_command":  launchCommand,
			"install_command": installCommand,
			"activated":       activated,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) createToolHTTP(w http.ResponseWriter, r *http.Request) {
	var request createToolRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.AdminSessionID == "" || request.DisplayName == "" ||
		request.LaunchCommand == "" || request.InstallCommand == "" {
		http.Error(w, "admin session, display name, launch command, and install command are required", http.StatusBadRequest)
		return
	}
	if err := s.requireAdmin(r.Context(), request.AdminSessionID); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	var id string
	if err := s.pool.QueryRow(r.Context(), `
		INSERT INTO tools (display_name, launch_command, install_command)
		VALUES ($1, $2, $3) RETURNING id::text
	`, request.DisplayName, request.LaunchCommand, request.InstallCommand).Scan(&id); err != nil {
		http.Error(w, "could not create tool", http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"id": id, "display_name": request.DisplayName,
	})
}

func (s *Server) toggleToolHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request toggleToolRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.AdminSessionID == "" || request.ToolID == "" {
		http.Error(w, "admin session and tool ID are required", http.StatusBadRequest)
		return
	}
	if err := s.requireAdmin(r.Context(), request.AdminSessionID); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	var activated bool
	if err := s.pool.QueryRow(r.Context(), `
		UPDATE tools SET activated = NOT activated, updated_at = now()
		WHERE id = $1::uuid RETURNING activated
	`, request.ToolID).Scan(&activated); err != nil {
		http.Error(w, "tool not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": request.ToolID, "activated": activated})
}

func (s *Server) deleteToolHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request deleteToolRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.AdminSessionID == "" || request.ToolID == "" {
		http.Error(w, "admin session and tool ID are required", http.StatusBadRequest)
		return
	}
	if err := s.requireAdmin(r.Context(), request.AdminSessionID); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	tag, err := s.pool.Exec(r.Context(), `DELETE FROM tools WHERE id = $1::uuid`, request.ToolID)
	if err != nil || tag.RowsAffected() == 0 {
		http.Error(w, "tool not found or could not be deleted", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
