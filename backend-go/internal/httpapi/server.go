package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	pool *pgxpool.Pool
}

type adminLoginRequest struct {
	AdminID  string `json:"admin_id"`
	Password string `json:"password"`
}

type createStudentRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	StudentID      string `json:"student_id"`
	FullName       string `json:"full_name"`
	Password       string `json:"password"`
}

func New(pool *pgxpool.Pool) http.Handler {
	s := &Server{pool: pool}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/admin/login", s.adminLogin)
	mux.HandleFunc("/api/admin/students", s.students)
	mux.HandleFunc("/api/admin/students/delete", s.deleteStudentHTTP)
	mux.HandleFunc("/api/admin/students/reset-password", s.resetStudentPasswordHTTP)
	mux.HandleFunc("/api/admin/tools", s.toolsHandler)
	mux.HandleFunc("/api/admin/tools/toggle", s.toggleToolHTTP)
	mux.HandleFunc("/api/admin/tools/delete", s.deleteToolHTTP)
	mux.HandleFunc("/api/admin/workstations", s.workstations)
	mux.HandleFunc("/api/admin/workstation-events", s.workstationEvents)
	mux.HandleFunc("/api/admin/workstations/provision", s.provisionWorkstation)
	mux.HandleFunc("/api/admin/workstations/command", s.commandWorkstation)
	mux.HandleFunc("/api/admin/master/security", s.masterSecurityStatus)
	mux.HandleFunc("/api/admin/master/totp/enroll", s.enrollMasterTOTP)
	mux.HandleFunc("/api/admin/master/totp/verify", s.verifyMasterTOTP)
	mux.HandleFunc("/api/admin/master/password/change", s.changeMasterPassword)
	mux.HandleFunc("/api/admin/master/password/reset", s.resetMasterPassword)
	return cors(mux)
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5173")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Admin-Session")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) adminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request adminLoginRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.AdminID == "admin" && request.Password == "ayush28" {
		http.Error(w, "the known development password is disabled; restart the Master and set a new password", http.StatusUnauthorized)
		return
	}
	var userID, role string
	if err := s.pool.QueryRow(r.Context(), `
		SELECT id::text, role FROM users
		WHERE student_id = $1 AND password_hash = crypt($2, password_hash)
		  AND active = true
	`, request.AdminID, request.Password).Scan(&userID, &role); err != nil || role != "admin" {
		http.Error(w, "invalid administrator credentials", http.StatusUnauthorized)
		return
	}
	var sessionID string
	if err := s.pool.QueryRow(r.Context(), `
		INSERT INTO sessions (user_id) VALUES ($1::uuid)
		RETURNING id::text
	`, userID).Scan(&sessionID); err != nil {
		http.Error(w, "unable to create admin session", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"session_id": sessionID, "admin_id": request.AdminID})
}

func (s *Server) students(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listStudents(w, r)
	case http.MethodPost:
		s.createStudent(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) listStudents(w http.ResponseWriter, r *http.Request) {
	if err := s.requireAdmin(r.Context(), r.Header.Get("X-Admin-Session")); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT student_id, full_name, active FROM users
		WHERE role = 'student' ORDER BY student_id
	`)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	students := make([]map[string]any, 0)
	for rows.Next() {
		var id, name string
		var active bool
		if err := rows.Scan(&id, &name, &active); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		students = append(students, map[string]any{"student_id": id, "full_name": name, "active": active})
	}
	writeJSON(w, http.StatusOK, students)
}

func (s *Server) createStudent(w http.ResponseWriter, r *http.Request) {
	var request createStudentRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.AdminSessionID == "" || request.StudentID == "" || request.FullName == "" || request.Password == "" {
		http.Error(w, "administrator session, student ID, full name, and password are required", http.StatusBadRequest)
		return
	}
	if err := s.requireAdmin(r.Context(), request.AdminSessionID); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	if _, err := s.pool.Exec(r.Context(), `
		INSERT INTO users (student_id, full_name, password_hash, role)
		VALUES ($1, $2, crypt($3, gen_salt('bf')), 'student')
	`, request.StudentID, request.FullName, request.Password); err != nil {
		http.Error(w, "student ID already exists or could not be created", http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"student_id": request.StudentID, "full_name": request.FullName})
}

func (s *Server) workstations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.requireAdmin(r.Context(), r.Header.Get("X-Admin-Session")); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT w.hostname, COALESCE(w.ip_address::text, ''), w.operating_system,
			CASE
				WHEN w.last_heartbeat_at > now() - interval '30 seconds' THEN 'online'
				ELSE 'offline'
			END, COALESCE(u.student_id, ''), COALESCE(u.full_name, ''),
			COALESCE(w.active_application, ''), w.cpu_percent, w.memory_percent,
			w.last_heartbeat_at, w.shell_state, w.shell_state_changed_at
		FROM workstations w LEFT JOIN users u ON u.id = w.assigned_student_id
		ORDER BY w.hostname
	`)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	result := make([]map[string]any, 0)
	for rows.Next() {
		var hostname, ip, osName, status, studentID, studentName, application string
		var cpu, memory int
		var lastHeartbeat, shellStateChangedAt any
		var shellState string
		if err := rows.Scan(&hostname, &ip, &osName, &status, &studentID, &studentName,
			&application, &cpu, &memory, &lastHeartbeat, &shellState, &shellStateChangedAt); err != nil {
			http.Error(w, "database error", http.StatusInternalServerError)
			return
		}
		result = append(result, map[string]any{
			"hostname": hostname, "ip_address": ip, "operating_system": osName,
			"status": status, "student_id": studentID, "student_name": studentName,
			"active_application": application, "cpu_percent": cpu, "memory_percent": memory,
			"last_heartbeat_at": lastHeartbeat,
			"shell_state":       shellState, "shell_state_changed_at": shellStateChangedAt,
		})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) workstationEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.requireAdmin(r.Context(), r.Header.Get("X-Admin-Session")); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	rows, err := s.pool.Query(r.Context(), `
		SELECT w.hostname, e.event_type, e.details, e.occurred_at
		FROM workstation_events e
		JOIN workstations w ON w.id = e.workstation_id
		ORDER BY e.occurred_at DESC
		LIMIT 200
	`)
	if err != nil {
		http.Error(w, "workstation event history is unavailable", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	events := make([]map[string]any, 0)
	for rows.Next() {
		var hostname, eventType string
		var details any
		var occurredAt time.Time
		if err := rows.Scan(&hostname, &eventType, &details, &occurredAt); err != nil {
			http.Error(w, "workstation event history is unavailable", http.StatusInternalServerError)
			return
		}
		events = append(events, map[string]any{
			"hostname": hostname, "event_type": eventType, "details": details,
			"occurred_at": occurredAt.UTC().Format(time.RFC3339Nano),
		})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "workstation event history is unavailable", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (s *Server) requireAdmin(ctx context.Context, sessionID string) error {
	var role string
	if err := s.pool.QueryRow(ctx, `
		SELECT u.role FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.id = $1::uuid AND s.active = true
	`, sessionID).Scan(&role); err != nil || role != "admin" {
		return errors.New("administrator authentication required")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
