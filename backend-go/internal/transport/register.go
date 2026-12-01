package transport

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	labv1 "labmanagement/backend-go/proto/lab/v1"
)

func Register(server *grpc.Server, pool *pgxpool.Pool, requireClientCertificate bool) {
	labv1.RegisterLabControlServer(server, &service{
		UnimplementedLabControlServer: labv1.UnimplementedLabControlServer{},
		pool:                          pool,
		requireClientCertificate:      requireClientCertificate,
	})
}

type service struct {
	labv1.UnimplementedLabControlServer
	pool                     *pgxpool.Pool
	requireClientCertificate bool
}

func (s *service) ReportHeartbeat(ctx context.Context, heartbeat *labv1.Heartbeat) (*labv1.Empty, error) {
	if err := s.validateWorkstationCertificate(ctx, heartbeat.GetHostname()); err != nil {
		return nil, err
	}
	var workstationID string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO workstations (
			hostname, ip_address, operating_system, status,
			active_application, cpu_percent, memory_percent, last_heartbeat_at
		) VALUES ($1, NULLIF($2, '')::inet, $3, $4, NULLIF($5, ''), $6, $7, now())
		ON CONFLICT (hostname) DO UPDATE SET
			ip_address = EXCLUDED.ip_address,
			operating_system = EXCLUDED.operating_system,
			status = EXCLUDED.status,
			active_application = EXCLUDED.active_application,
			cpu_percent = EXCLUDED.cpu_percent,
			memory_percent = EXCLUDED.memory_percent,
			last_heartbeat_at = now(),
			updated_at = now()
		RETURNING id::text
	`, heartbeat.GetHostname(), heartbeat.GetIpAddress(), heartbeat.GetOperatingSystem(),
		heartbeat.GetStatus(), heartbeat.GetActiveApplication(), heartbeat.GetCpuPercent(),
		heartbeat.GetMemoryPercent()).Scan(&workstationID)
	if err != nil {
		return nil, err
	}
	if heartbeat.GetShellState() != "" {
		if err := s.recordShellState(ctx, workstationID, heartbeat.GetShellState(), "", nil); err != nil {
			return nil, err
		}
	}
	return &labv1.Empty{}, nil
}

func (s *service) ReportWorkstationShellState(ctx context.Context, request *labv1.WorkstationShellState) (*labv1.Empty, error) {
	if err := s.validateWorkstationCertificate(ctx, request.GetHostname()); err != nil {
		return nil, err
	}
	var workstationID string
	if err := s.pool.QueryRow(ctx, `
		SELECT id::text FROM workstations WHERE hostname = $1
	`, request.GetHostname()).Scan(&workstationID); err != nil {
		return nil, err
	}
	if err := s.recordShellState(ctx, workstationID, request.GetState(), request.GetStudentId(), nil); err != nil {
		return nil, err
	}
	return &labv1.Empty{}, nil
}

func (s *service) recordShellState(ctx context.Context, workstationID, state, studentID string, actorID *string) error {
	if state != "student_login" && state != "student_session" &&
		state != "windows_signin_pending" && state != "windows_signin" &&
		state != "windows_desktop" && state != "unconfigured" {
		return errors.New("invalid workstation shell state")
	}
	var changed bool
	err := s.pool.QueryRow(ctx, `
		UPDATE workstations
		SET shell_state = $2, shell_state_changed_at = now(), updated_at = now()
		WHERE id = $1::uuid AND shell_state IS DISTINCT FROM $2
		RETURNING true
	`, workstationID, state).Scan(&changed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO workstation_events (workstation_id, actor_user_id, event_type, details)
		VALUES ($1::uuid, $2::uuid, 'shell_state_changed',
			jsonb_build_object('state', $3, 'student_id', NULLIF($4, '')))
	`, workstationID, actorID, state, studentID)
	return err
}

func (s *service) AuthorizeTeacherShellExit(ctx context.Context, request *labv1.TeacherShellExitRequest) (*labv1.Empty, error) {
	if request.GetCredentials() == nil || request.GetCredentials().GetStudentId() == "" ||
		request.GetCredentials().GetPassword() == "" || request.GetWorkstationHostname() == "" {
		return nil, errors.New("administrator ID, password, and workstation hostname are required")
	}
	if err := s.validateWorkstationCertificate(ctx, request.GetWorkstationHostname()); err != nil {
		return nil, err
	}
	if request.GetCredentials().GetStudentId() == "admin" &&
		request.GetCredentials().GetPassword() == "ayush28" {
		return nil, errors.New("the known development Master password is disabled")
	}
	var adminID string
	if err := s.pool.QueryRow(ctx, `
		SELECT id::text FROM users
		WHERE student_id = $1 AND password_hash = crypt($2, password_hash)
		  AND active = true AND role = 'admin'
	`, request.GetCredentials().GetStudentId(), request.GetCredentials().GetPassword()).Scan(&adminID); err != nil {
		return nil, errors.New("invalid administrator credentials")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var workstationID string
	if err := tx.QueryRow(ctx, `
		SELECT id::text FROM workstations
		WHERE hostname = $1 AND status = 'online'
		  AND last_heartbeat_at > now() - interval '30 seconds'
		FOR UPDATE
	`, request.GetWorkstationHostname()).Scan(&workstationID); err != nil {
		return nil, errors.New("workstation is not connected to the Master PC")
	}
	if _, err := tx.Exec(ctx, `
		UPDATE workstations
		SET shell_state = 'windows_signin_pending', shell_state_changed_at = now(), updated_at = now()
		WHERE id = $1::uuid
	`, workstationID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO workstation_events (workstation_id, actor_user_id, event_type, details)
		VALUES ($1::uuid, $2::uuid, 'teacher_shell_exit_authorized',
			jsonb_build_object('hostname', $3))
	`, workstationID, adminID, request.GetWorkstationHostname()); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &labv1.Empty{}, nil
}

func (s *service) StreamWorkstation(heartbeat *labv1.Heartbeat, stream grpc.ServerStreamingServer[labv1.AdminCommand]) error {
	if err := s.validateWorkstationCertificate(stream.Context(), heartbeat.GetHostname()); err != nil {
		return err
	}

	if _, err := s.ReportHeartbeat(stream.Context(), heartbeat); err != nil {
		return err
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-ticker.C:
			rows, err := s.pool.Query(stream.Context(), `
					SELECT c.id::text, c.command_type, COALESCE(c.tool_id, ''), w.id::text
					FROM workstation_commands c
					JOIN workstations w ON w.id = c.workstation_id
					WHERE w.hostname = $1 AND c.delivered_at IS NULL
					ORDER BY c.created_at
				`, heartbeat.GetHostname())
			if err != nil {
				return err
			}
			for rows.Next() {
				var commandID, commandType, toolID, workstationID string
				if err := rows.Scan(&commandID, &commandType, &toolID, &workstationID); err != nil {
					rows.Close()
					return err
				}
				command := &labv1.AdminCommand{
					WorkstationId: workstationID,
					Type:          commandTypeValue(commandType),
					ToolId:        toolID,
				}
				if err := stream.Send(command); err != nil {
					rows.Close()
					return err
				}
				if _, err := s.pool.Exec(stream.Context(),
					`UPDATE workstation_commands SET delivered_at = now() WHERE id = $1::uuid`, commandID); err != nil {
					rows.Close()
					return err
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		}
	}
}

func (s *service) ConnectWorkstation(stream grpc.BidiStreamingServer[labv1.Heartbeat, labv1.AdminCommand]) error {
	heartbeat, err := stream.Recv()
	if err != nil {
		return err
	}
	if err := s.validateWorkstationCertificate(stream.Context(), heartbeat.GetHostname()); err != nil {
		return err
	}
	if _, err := s.ReportHeartbeat(stream.Context(), heartbeat); err != nil {
		return err
	}

	for {
		heartbeat, err := stream.Recv()
		if err != nil {
			return err
		}
		if err := s.validateWorkstationCertificate(stream.Context(), heartbeat.GetHostname()); err != nil {
			return err
		}
		if _, err := s.ReportHeartbeat(stream.Context(), heartbeat); err != nil {
			return err
		}
		if err := s.sendPendingCommands(stream.Context(), heartbeat.GetHostname(), stream); err != nil {
			return err
		}
	}
}

func (s *service) sendPendingCommands(ctx context.Context, hostname string, stream grpc.ServerStreamingServer[labv1.AdminCommand]) error {
	rows, err := s.pool.Query(ctx, `
		SELECT c.id::text, c.command_type, COALESCE(c.tool_id, ''), w.id::text
		FROM workstation_commands c
		JOIN workstations w ON w.id = c.workstation_id
		WHERE w.hostname = $1 AND c.delivered_at IS NULL
		ORDER BY c.created_at
	`, hostname)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var commandID, commandType, toolID, workstationID string
		if err := rows.Scan(&commandID, &commandType, &toolID, &workstationID); err != nil {
			return err
		}
		command := &labv1.AdminCommand{
			WorkstationId: workstationID,
			Type:          commandTypeValue(commandType),
			ToolId:        toolID,
		}
		if err := stream.Send(command); err != nil {
			return err
		}

		if _, err := s.pool.Exec(ctx,
			`UPDATE workstation_commands SET delivered_at = now() WHERE id = $1::uuid`, commandID); err != nil {
			return err
		}
	}
	return rows.Err()
}

func commandTypeValue(commandType string) labv1.AdminCommand_Type {
	switch commandType {
	case "lock":
		return labv1.AdminCommand_LOCK
	case "unlock":
		return labv1.AdminCommand_UNLOCK
	case "logout":
		return labv1.AdminCommand_LOGOUT
	case "reboot":
		return labv1.AdminCommand_REBOOT
	case "shutdown":
		return labv1.AdminCommand_SHUTDOWN
	case "install":
		return labv1.AdminCommand_INSTALL
	case "restore_windows_shell":
		return labv1.AdminCommand_RESTORE_WINDOWS_SHELL
	case "block_internet":
		return labv1.AdminCommand_BLOCK_INTERNET
	case "unblock_internet":
		return labv1.AdminCommand_UNBLOCK_INTERNET
	case "full_uninstall":
		return labv1.AdminCommand_FULL_UNINSTALL
	default:
		return labv1.AdminCommand_TYPE_UNSPECIFIED
	}
}

func (s *service) Login(ctx context.Context, request *labv1.LoginRequest) (*labv1.LoginResponse, error) {
	if request.GetCredentials() == nil || request.GetCredentials().GetStudentId() == "" ||
		request.GetCredentials().GetPassword() == "" {
		return nil, errors.New("student ID and password are required")
	}
	if err := s.validateWorkstationCertificate(ctx, request.GetWorkstationHostname()); err != nil {
		return nil, err
	}

	var user labv1.Student
	var passwordHash string
	err := s.pool.QueryRow(ctx, `
			SELECT id::text, student_id, full_name, active, role, password_hash
			FROM users
			WHERE student_id = $1 AND active = true
			  AND password_hash = crypt($2, password_hash)
		`, request.GetCredentials().GetStudentId(), request.GetCredentials().GetPassword()).Scan(
		&user.Id, &user.StudentId, &user.FullName, &user.Active, &user.Role, &passwordHash)
	if err != nil {
		return nil, fmt.Errorf("invalid credentials")
	}
	if user.Role != "student" {
		return nil, errors.New("administrator credentials cannot start a student session")
	}

	var workstationID string
	if request.GetWorkstationHostname() != "" {
		err = s.pool.QueryRow(ctx, `
			SELECT id::text
			FROM workstations
			WHERE hostname = $1
			  AND status = 'online'
			  AND last_heartbeat_at > now() - interval '30 seconds'
		`, request.GetWorkstationHostname()).Scan(&workstationID)
		if err != nil {
			return nil, fmt.Errorf("workstation is not connected to the Master PC")
		}
	}
	if workstationID == "" {
		return nil, errors.New("workstation hostname is required")
	}

	var sessionID string
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		UPDATE sessions
		SET active = false, logout_at = now()
		WHERE workstation_id = $1::uuid
		  AND active = true
		  AND user_id IN (SELECT id FROM users WHERE role = 'student')
	`, workstationID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE workstations
		SET assigned_student_id = $1::uuid, updated_at = now()
		WHERE id = $2::uuid
	`, user.Id, workstationID); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO sessions (user_id, workstation_id)
		VALUES ($1::uuid, $2::uuid)
		RETURNING id::text
	`, user.Id, workstationID).Scan(&sessionID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	if err := s.recordShellState(ctx, workstationID, "student_session", user.StudentId, &user.Id); err != nil {
		return nil, err
	}

	toolRows, err := s.pool.Query(ctx, `
		SELECT id::text, display_name, launch_command, install_command, activated
		FROM tools
		WHERE activated = true
		ORDER BY display_name
	`)
	var tools []*labv1.Tool
	if err == nil {
		defer toolRows.Close()
		for toolRows.Next() {
			var t labv1.Tool
			if err := toolRows.Scan(&t.Id, &t.DisplayName, &t.LaunchCommand, &t.InstallCommand, &t.Activated); err == nil {
				tools = append(tools, &t)
			}
		}
	}

	return &labv1.LoginResponse{SessionId: sessionID, Student: &user, Tools: tools}, nil
}

func (s *service) Logout(ctx context.Context, request *labv1.StudentLogoutRequest) (*labv1.Empty, error) {
	if request.GetSessionId() == "" || request.GetWorkstationHostname() == "" {
		return nil, errors.New("student session and workstation hostname are required")
	}
	if err := s.validateWorkstationCertificate(ctx, request.GetWorkstationHostname()); err != nil {
		return nil, err
	}
	var workstationID, studentID, userID string
	err := s.pool.QueryRow(ctx, `
		UPDATE sessions s
		SET active = false, logout_at = now()
		FROM workstations w, users u
		WHERE s.id = $1::uuid AND s.workstation_id = w.id
		  AND s.user_id = u.id AND u.role = 'student'
		  AND s.active = true AND w.hostname = $2
		RETURNING w.id::text, u.student_id, u.id::text
	`, request.GetSessionId(), request.GetWorkstationHostname()).Scan(&workstationID, &studentID, &userID)
	if err != nil {
		return nil, errors.New("active student session was not found for this workstation")
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE workstations SET assigned_student_id = NULL, updated_at = now()
		WHERE id = $1::uuid
	`, workstationID); err != nil {
		return nil, err
	}
	if err := s.recordShellState(ctx, workstationID, "student_login", studentID, &userID); err != nil {
		return nil, err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO workstation_events (workstation_id, actor_user_id, event_type, details)
		VALUES ($1::uuid, $2::uuid, 'student_logout', jsonb_build_object('student_id', $3))
	`, workstationID, userID, studentID)
	if err != nil {
		return nil, err
	}
	return &labv1.Empty{}, nil
}

func (s *service) CreateStudent(ctx context.Context, request *labv1.CreateStudentRequest) (*labv1.Student, error) {
	if request.GetAdminSessionId() == "" || request.GetStudentId() == "" || request.GetPassword() == "" {
		return nil, errors.New("admin session, student ID, and password are required")
	}
	if err := s.requireAdminSession(ctx, request.GetAdminSessionId()); err != nil {
		return nil, err
	}
	var student labv1.Student
	err := s.pool.QueryRow(ctx, `
			INSERT INTO users (student_id, full_name, password_hash, role)
			VALUES ($1, $2, crypt($3, gen_salt('bf')), 'student')
			RETURNING id::text, student_id, full_name, active, role
		`, request.GetStudentId(), request.GetFullName(), request.GetPassword()).Scan(
		&student.Id, &student.StudentId, &student.FullName, &student.Active, &student.Role)
	if err != nil {
		return nil, err
	}
	return &student, nil
}

func (s *service) RestoreWindowsShell(ctx context.Context, request *labv1.RestorePcRequest) (*labv1.Empty, error) {
	if err := s.requireAdminSession(ctx, request.GetAdminSessionId()); err != nil {
		return nil, err
	}
	_, err := s.pool.Exec(ctx, `
			INSERT INTO workstation_commands (workstation_id, command_type)
			SELECT id, 'restore_windows_shell' FROM workstations WHERE hostname = $1
		`, request.GetWorkstationHostname())
	if err != nil {
		return nil, err
	}
	return &labv1.Empty{}, nil
}

func (s *service) requireAdminSession(ctx context.Context, sessionID string) error {
	var role string
	err := s.pool.QueryRow(ctx, `
			SELECT u.role FROM sessions s JOIN users u ON u.id = s.user_id
			WHERE s.id = $1::uuid AND s.active = true
		`, sessionID).Scan(&role)
	if err != nil || role != "admin" {
		return errors.New("admin authentication required")
	}
	return nil
}

func (s *service) ListWorkstations(_ *labv1.Empty, stream grpc.ServerStreamingServer[labv1.Workstation]) error {
	rows, err := s.pool.Query(stream.Context(), `
		SELECT hostname, COALESCE(ip_address::text, ''), operating_system, status,
		       COALESCE(active_application, ''), cpu_percent, memory_percent,
		       COALESCE(EXTRACT(EPOCH FROM last_heartbeat_at)::bigint, 0)
		FROM workstations ORDER BY hostname
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var workstation labv1.Workstation
		if err := rows.Scan(
			&workstation.Hostname, &workstation.IpAddress, &workstation.OperatingSystem,
			&workstation.Status, &workstation.ActiveApplication, &workstation.CpuPercent,
			&workstation.MemoryPercent, &workstation.LastHeartbeatUnix,
		); err != nil {
			return err
		}
		if err := stream.Send(&workstation); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *service) ListTools(_ *labv1.Empty, stream grpc.ServerStreamingServer[labv1.Tool]) error {
	rows, err := s.pool.Query(stream.Context(), `
		SELECT id::text, display_name, launch_command, install_command, activated
		FROM tools ORDER BY display_name
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var tool labv1.Tool
		if err := rows.Scan(&tool.Id, &tool.DisplayName, &tool.LaunchCommand,
			&tool.InstallCommand, &tool.Activated); err != nil {
			return err
		}
		if err := stream.Send(&tool); err != nil {
			return err
		}
	}
	return rows.Err()
}
