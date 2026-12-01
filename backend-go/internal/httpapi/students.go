package httpapi

import (
	"encoding/json"
	"net/http"
)

type deleteStudentRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	StudentID      string `json:"student_id"`
}

type resetPasswordRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	StudentID      string `json:"student_id"`
	NewPassword    string `json:"new_password"`
}

func (s *Server) deleteStudentHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request deleteStudentRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.AdminSessionID == "" || request.StudentID == "" {
		http.Error(w, "admin session and student ID are required", http.StatusBadRequest)
		return
	}
	if err := s.requireAdmin(r.Context(), request.AdminSessionID); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	tag, err := s.pool.Exec(r.Context(), `
		DELETE FROM users WHERE student_id = $1 AND role = 'student'
	`, request.StudentID)
	if err != nil || tag.RowsAffected() == 0 {
		http.Error(w, "student not found or could not be deleted", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "student_id": request.StudentID})
}

func (s *Server) resetStudentPasswordHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request resetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if request.AdminSessionID == "" || request.StudentID == "" || request.NewPassword == "" {
		http.Error(w, "admin session, student ID, and new password are required", http.StatusBadRequest)
		return
	}
	if err := s.requireAdmin(r.Context(), request.AdminSessionID); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	tag, err := s.pool.Exec(r.Context(), `
		UPDATE users SET password_hash = crypt($1, gen_salt('bf')), updated_at = now()
		WHERE student_id = $2 AND role = 'student'
	`, request.NewPassword, request.StudentID)
	if err != nil || tag.RowsAffected() == 0 {
		http.Error(w, "student not found or password could not be reset", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_reset", "student_id": request.StudentID})
}
