# Architecture

## Runtime topology

```text
React/Vite admin UI
          |
          | gRPC-Web gateway or local admin adapter
          v
Go master service ---- PostgreSQL
          ^
          | gRPC over TLS
          |
Windows 11 .NET 8 WPF clients
```

The Go service is the authority for accounts, registered workstations, active
sessions, telemetry, commands, software catalogues, installation jobs, and
audit events. PostgreSQL is the only persistent store. Student accounts are
global to the lab: a valid ID and password can create a session on any
registered workstation.

## Boundaries

### Go master service

- `cmd/master`: process configuration and startup.
- `internal/store`: PostgreSQL pool and repository implementations.
- `internal/transport`: generated gRPC service registration and request
  authentication.
- `migrations`: versioned schema.

The service must validate every administrator operation, authorize every
student operation against the active session, and write audit events for
privileged operations.

### .NET WPF client

The WPF application is the visible Windows shell. `LabAgent` is a separate
LocalSystem Windows Service that owns privileged operations such as lock,
logout, reboot, and shutdown. The visible shell must never run as
administrator.

The agent connects outbound to the Go service with a workstation client
certificate, reports heartbeats over a bidirectional stream, receives commands,
and registers the workstation from its hostname and telemetry.

### React/Vite admin UI

The browser UI contains no database access and no privileged local execution.
It calls an authenticated admin API adapter backed by the Go service. It
renders live workstation state from the service stream and treats server
responses as authoritative.

## Security decisions

- Passwords are stored as salted, slow password hashes; plaintext passwords
  are never persisted.
- TLS is required outside local development.
- Clients authenticate with a per-workstation credential or certificate.
- Installation requests use an allowlisted package catalogue; arbitrary shell
  commands are not accepted from the browser.
- Every lock, logout, reboot, shutdown, reset, and installation is
  audited.
- The WPF shell is not sufficient by itself for hardened kiosk security.
  Windows Assigned Access, AppLocker, policy configuration, and a dedicated
  service account are required for deployment.
