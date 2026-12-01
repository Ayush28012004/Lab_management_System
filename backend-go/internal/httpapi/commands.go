package httpapi

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

type workstationCommandRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	Hostname       string `json:"hostname"`
	Command        string `json:"command"`
	ToolID         string `json:"tool_id"`
}

func (s *Server) commandWorkstation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request workstationCommandRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if err := s.requireAdmin(r.Context(), request.AdminSessionID); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	allowed := map[string]bool{
		"lock": true, "logout": true, "reboot": true, "shutdown": true,
		"block_internet": true, "unblock_internet": true, "install": true,
		"full_uninstall": true,
	}
	isBroadcast := request.Hostname == "ALL" || request.Hostname == "*"
	if (!isBroadcast && !validHostname(request.Hostname)) ||
		!allowed[request.Command] ||
		(request.Command == "full_uninstall" && isBroadcast) {
		http.Error(w, "invalid workstation or command", http.StatusBadRequest)
		return
	}
	targetToolID := request.ToolID
	if request.Command == "install" {
		if targetToolID == "" {
			http.Error(w, "install requires a valid tool ID or package name", http.StatusBadRequest)
			return
		}
		var installCmd string
		var activated bool
		err := s.pool.QueryRow(r.Context(), `
			SELECT install_command, activated FROM tools
			WHERE id::text = $1 OR install_command = $1 OR install_command ILIKE '%' || $1 || '%' OR display_name ILIKE $1
			LIMIT 1
		`, targetToolID).Scan(&installCmd, &activated)
		if err != nil || !activated {
			http.Error(w, "tool is not in catalogue or not activated", http.StatusBadRequest)
			return
		}
		rePkg := regexp.MustCompile(`--id\s+([^\s]+)`)
		if m := rePkg.FindStringSubmatch(installCmd); len(m) > 1 {
			targetToolID = m[1]
		} else if !strings.Contains(installCmd, " ") && installCmd != "" {
			targetToolID = installCmd
		}
	}
	if isBroadcast {
		tag, err := s.pool.Exec(r.Context(), `
			INSERT INTO workstation_commands (workstation_id, command_type, tool_id)
			SELECT id, $1, NULLIF($2, '') FROM workstations
		`, request.Command, targetToolID)
		if err != nil {
			http.Error(w, "could not queue broadcast command", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"status": "queued_all", "count": tag.RowsAffected()})
		return
	}
	var queued int
	query := `
		INSERT INTO workstation_commands (workstation_id, command_type, tool_id)
		SELECT id, $2, NULLIF($3, '') FROM workstations WHERE hostname = $1
	`
	if request.Command == "full_uninstall" {
		query = `
			INSERT INTO workstation_commands (workstation_id, command_type, tool_id)
			SELECT id, $2, NULLIF($3, '') FROM workstations
			WHERE hostname = $1
			  AND status = 'online'
			  AND last_heartbeat_at > now() - interval '30 seconds'
		`
	}
	if err := s.pool.QueryRow(r.Context(), query+`RETURNING 1`,
		request.Hostname, request.Command, targetToolID).Scan(&queued); err != nil {
		http.Error(w, "workstation is not registered or command could not be queued", http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "queued"})
}
