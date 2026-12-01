# Lab Management System — Complete Project Summary Report

> **A centralized, enterprise-grade computer lab management platform that enables a single administrator to provision, monitor, secure, and control 20+ Windows workstations in real time from a unified web dashboard.**

---

## 1. Project Overview

The Lab Management System is a full-stack, polyglot distributed application built to manage educational computer labs at scale. It replaces manual, per-PC administration with a centralized hub-and-spoke architecture where one **Master PC** running a Go backend governs all student workstations through encrypted gRPC channels, while an administrator operates everything from a modern React web dashboard.

The system handles the complete lifecycle of lab operations: **student identity management**, **remote software deployment**, **real-time hardware telemetry**, **workstation security lockdown**, and **one-click lab-wide broadcast commands** — all without touching a single client machine after initial provisioning.

---

## 2. System Architecture

```mermaid
flowchart TD
    subgraph Master["🖥️ Master PC (Administrator Hub)"]
        AdminUI["React + TypeScript Admin GUI\n:5173"]
        GoBackend["Go Backend Server\nHTTP REST :8080 | gRPC :8443"]
        Postgres["PostgreSQL 16 Database\n:5432"]
        AdminUI --> GoBackend
        GoBackend --> Postgres
    end

    subgraph Workstations["🖥️ 20+ Student Workstations"]
        direction LR
        subgraph PC1["LAB-PC-01"]
            Client1["LabClient.exe\n(.NET 8 WPF)"]
            Agent1["LabAgent.exe\n(Windows Service)"]
        end
        subgraph PC2["LAB-PC-02"]
            Client2["LabClient.exe"]
            Agent2["LabAgent.exe"]
        end
        subgraph PCn["LAB-PC-N"]
            ClientN["LabClient.exe"]
            AgentN["LabAgent.exe"]
        end
    end

    GoBackend <-->|"Mutual TLS (mTLS)\nBidirectional gRPC Stream"| Agent1
    GoBackend <-->|"mTLS gRPC"| Agent2
    GoBackend <-->|"mTLS gRPC"| AgentN
    Client1 -->|"gRPC Login + Command Stream"| GoBackend
    Client2 --> GoBackend
    ClientN --> GoBackend
```

### Architecture Pattern
**Centralized Hub-and-Spoke** — a single Master PC is the authority for all identities, sessions, telemetry, commands, software catalogues, and audit events. Student workstations are stateless clients that authenticate inbound and stream telemetry outbound over persistent gRPC connections.

---

## 3. Technology Stack

| Layer | Technology | Details |
|---|---|---|
| **Backend Server** | Go 1.23 | gRPC control service + RESTful HTTP admin API, clean architecture (`cmd/`, `internal/`, `proto/`) |
| **Database** | PostgreSQL 16 | 7 normalized tables, UUID primary keys, `pgcrypto` extension for bcrypt password hashing, connection pooling via `pgx/v5` (max 24 connections) |
| **Admin Dashboard** | React 18 + TypeScript + Vite 6 | Real-time polling dashboard (3-second refresh), Vitest unit tests |
| **Student Client** | .NET 8 / C# / WPF (XAML) | Full-screen kiosk-style login shell and tile launcher, self-contained Windows x64 publish |
| **Background Agent** | .NET 8 / C# / Windows Service | `LabManagementAgent` service running as `LocalSystem`, bidirectional heartbeat streaming, remote command execution |
| **Transport Protocol** | gRPC + Protocol Buffers (proto3) | 11 RPC methods, bidirectional streaming for heartbeats and command delivery |
| **Security** | Mutual TLS (mTLS) with private PKI | Auto-generated Root CA, per-workstation X.509 client certificates, TLS 1.3 minimum |
| **Package Management** | Windows Package Manager (winget) | Silent, remote, allowlisted software installation across all PCs |
| **DevOps / Scripting** | PowerShell 5.1/7 | 8 automation scripts for startup, secure mode, certificate generation, database backup/restore, workstation provisioning |
| **Containerization** | Docker Compose (optional) | PostgreSQL 18 container for isolated development |

---

## 4. Database Schema

The system uses **7 normalized PostgreSQL tables** with referential integrity, UUID keys, and timestamped audit columns:

```mermaid
erDiagram
    USERS {
        uuid id PK
        text student_id UK
        text full_name
        text password_hash
        text role "admin | student"
        boolean active
        timestamptz created_at
    }
    WORKSTATIONS {
        uuid id PK
        text hostname UK
        inet ip_address
        macaddr mac_address
        text operating_system
        text status
        uuid assigned_student_id FK
        text active_application
        int cpu_percent
        int memory_percent
        timestamptz last_heartbeat_at
    }
    TOOLS {
        uuid id PK
        text display_name
        text launch_command
        text install_command
        boolean activated
    }
    WORKSTATION_TOOLS {
        uuid workstation_id FK
        uuid tool_id FK
        timestamptz installed_at
    }
    SESSIONS {
        uuid id PK
        uuid user_id FK
        uuid workstation_id FK
        timestamptz login_at
        timestamptz logout_at
        boolean active
    }
    ACTIVITY_EVENTS {
        uuid id PK
        uuid user_id FK
        uuid workstation_id FK
        text event_type
        text application_name
        int cpu_percent
        int memory_percent
        timestamptz occurred_at
    }
    WORKSTATION_COMMANDS {
        uuid id PK
        uuid workstation_id FK
        text command_type
        text tool_id
        timestamptz created_at
        timestamptz delivered_at
    }

    USERS ||--o{ SESSIONS : "authenticates"
    USERS ||--o{ ACTIVITY_EVENTS : "generates"
    WORKSTATIONS ||--o{ SESSIONS : "hosts"
    WORKSTATIONS ||--o{ ACTIVITY_EVENTS : "reports"
    WORKSTATIONS ||--o{ WORKSTATION_COMMANDS : "receives"
    WORKSTATIONS ||--o{ WORKSTATION_TOOLS : "has installed"
    TOOLS ||--o{ WORKSTATION_TOOLS : "installed on"
    USERS ||--o| WORKSTATIONS : "assigned to"
```

---

## 5. gRPC API Contract (11 RPCs)

The `LabControl` gRPC service defines the control plane between Master and workstations:

| RPC | Direction | Purpose |
|---|---|---|
| `Login` | Client → Master | Student authentication; returns session ID + approved tool list |
| `ConnectWorkstation` | Bidirectional stream | Agent heartbeat stream ↔ admin command delivery |
| `StreamWorkstation` | Server stream | Lightweight command stream for the WPF client |
| `ReportHeartbeat` | Client → Master | One-shot telemetry report (CPU, RAM, active app, OS) |
| `CreateStudent` | Admin → Master | Provision a new student identity |
| `ResetStudentPassword` | Admin → Master | Reset a student's bcrypt password |
| `DeleteStudent` | Admin → Master | Remove a student account and revoke sessions |
| `ListWorkstations` | Admin → Master | Stream all registered workstations with live status |
| `ListTools` | Admin → Master | Stream the software catalogue |
| `SetToolActivated` | Admin → Master | Toggle tool visibility for students |
| `PushInstall` | Admin → Master | Queue a silent `winget install` on target workstations |
| `RestoreWindowsShell` | Admin → Master | Remotely restore Windows Explorer on a kiosk PC |

---

## 6. HTTP REST Admin API

The Go backend also exposes 10 authenticated REST endpoints for the React dashboard:

| Endpoint | Method | Function |
|---|---|---|
| `/api/admin/login` | POST | Administrator authentication + session creation |
| `/api/admin/students` | GET | List all student accounts |
| `/api/admin/students` | POST | Create a new student account |
| `/api/admin/students/delete` | POST | Delete a student account |
| `/api/admin/students/reset-password` | POST | Reset a student's password |
| `/api/admin/tools` | GET/POST | List or add tools to the catalogue |
| `/api/admin/tools/toggle` | POST | Activate/deactivate a tool |
| `/api/admin/tools/delete` | POST | Remove a tool from the catalogue |
| `/api/admin/workstations` | GET | List workstations with live telemetry |
| `/api/admin/workstations/provision` | POST | Generate and download a workstation setup bundle (.zip) |
| `/api/admin/workstations/command` | POST | Send a command to one workstation or broadcast to ALL |

---

## 7. Core Feature Modules

### 7.1 Identity & Access Management
- **Centralized student provisioning**: Create accounts with student ID, full name, and secure password
- **Bcrypt password hashing** via PostgreSQL `pgcrypto` extension with `gen_salt('bf')`
- **Role-based access**: `admin` and `student` roles with session-based authorization
- **Full lifecycle management**: Create, deactivate, reactivate, reset password, delete
- **Global credentials**: One identity works on any registered workstation in the lab

### 7.2 Real-Time Monitoring & Telemetry
- **Live dashboards** refreshing every 3 seconds with:
  - Online/offline status (30-second heartbeat timeout)
  - CPU and memory utilization (percentage bars)
  - Active foreground application
  - Signed-in student identity
  - Last heartbeat timestamp
- **Bidirectional gRPC streaming** for persistent telemetry delivery
- **Activity event logging** to PostgreSQL for audit trails

### 7.3 Remote Software Deployment
- **Tool Catalogue Management**: Add tools with display name, launch command, and winget package ID
- **"Installed ≠ Activated" principle**: Software can be installed but hidden from students
- **Silent lab-wide push install**: One click queues `winget install --id "<pkg>" --exact --silent` across all 20+ PCs
- **Allowlisted package validation**: Agent validates tool IDs against alphanumeric + `.`, `_`, `-` characters only — arbitrary shell commands are rejected
- **Pre-seeded baseline**: VS Code, Windows Terminal, Notepad, and isolated Temp Files Space

### 7.4 Lab-Wide Broadcast Controls
One-click instant commands to all workstations simultaneously:

| Command | Action |
|---|---|
| 🔒 Lock All | Lock all workstation screens instantly |
| 🚪 Log Out All | Force-logout all active student sessions |
| 🔄 Reboot All | Reboot all PCs with 5-second delay |
| ⚡ Shutdown All | Shut down all PCs at session end |
| 🚫 Block Internet All | Enforce Windows Firewall outbound block rule |
| 🌐 Unblock Internet All | Remove firewall block, restore internet |
| 🚀 Push Install All | Silent software deployment to every PC |

### 7.5 Workstation Security Sandbox
- **Windows Shell Replacement**: `LabClient.exe` replaces `explorer.exe` via `Winlogon\Shell` registry key
- **Full-screen kiosk mode**: `WindowStyle=None`, `WindowState=Maximized`, `Topmost=True`, `ResizeMode=NoResize`
- **Task Manager suppression**: `DisableTaskMgr` Group Policy enforcement
- **Alt+F4 prevention**: `OnClosing(e)` event cancellation
- **Isolated student workspace**: Per-student temp directory (`%TEMP%\LabStudent_<id>`)
- **Remote recovery**: "Full Revert" restores Windows Explorer, removes agent, cleans up — all from the Master dashboard

### 7.6 Cryptographic Security & PKI
- **Private Certificate Authority**: Auto-generated RSA Root CA stored on Master only
- **Per-workstation X.509 certificates**: Unique client certificate per hostname, 2-year validity
- **Mutual TLS (mTLS)**: Both server and client authenticate each other; TLS 1.3 minimum
- **Certificate chain validation**: Custom `X509Chain` trust verification against the private CA
- **Private key protection**: NTFS ACLs restrict cert directory to `SYSTEM` and `Administrators` only
- **Secure bundle packaging**: Automated ZIP generation containing CA cert, client cert/key, binaries, and installer

### 7.7 Zero-Touch Provisioning
- **One-click bundle download**: Enter hostname in dashboard → Master generates cert, packages binaries, returns ZIP
- **Self-contained deployments**: .NET 8 `win-x64` self-contained publish — no runtime install needed on clients
- **Automated installer**: `Install-LabAgent.cmd` → auto-elevates, installs service, registers startup, sets environment variables
- **Service auto-registration**: `LabManagementAgent` Windows Service with automatic startup

---

## 8. Project Structure

```text
Lab_management_system/
├── backend-go/                    # Go backend server
│   ├── cmd/
│   │   ├── master/main.go         # Entry point: gRPC + HTTP servers
│   │   ├── certgen/main.go        # PKI certificate generator
│   │   └── check-login/main.go    # CLI login verification tool
│   ├── internal/
│   │   ├── httpapi/               # REST API handlers (server, students, tools, provisioning, commands)
│   │   ├── store/postgres.go      # PostgreSQL connection pool (pgx/v5)
│   │   └── transport/             # gRPC service registration & auth middleware
│   ├── migrations/001_initial.sql # Database schema + seed data
│   └── proto/lab/v1/lab.proto     # gRPC contract (Protocol Buffers)
├── client-dotnet/                 # .NET 8 Windows clients
│   ├── LabClient/                 # WPF student shell (login + tile launcher)
│   │   ├── MainWindow.xaml        # XAML UI layout
│   │   └── MainWindow.xaml.cs     # Code-behind: auth, tile launch, command listener
│   └── LabAgent/                  # Background Windows Service
│       └── Program.cs             # Heartbeat streaming, command execution, uninstall
├── admin-vite/                    # React admin dashboard
│   └── src/
│       ├── main.tsx               # React entry point
│       ├── workstations.ts        # Workstation state types
│       └── styles.css             # Dashboard styling
├── scripts/                       # PowerShell automation (8 scripts)
│   ├── start-development.ps1      # Dev startup (DB connect, schema apply, launch)
│   ├── start-secure.ps1           # Production mTLS startup
│   ├── publish-workstation.ps1    # Compile self-contained .NET binaries
│   ├── configure-master-network.ps1 # Firewall rules
│   ├── backup-database.ps1        # PostgreSQL custom-format backup
│   ├── restore-database.ps1       # Database restore with safety checks
│   ├── generate-proto.ps1         # Protobuf code generation
│   └── postgresql.ps1             # DB connection helper module
├── docker/docker-compose.yml      # Optional PostgreSQL dev container
├── docs/                          # Technical documentation
│   ├── COMPLETE_IMPLEMENTATION_GUIDE.md
│   ├── ARCHITECTURE.md
│   └── DEVELOPMENT_PROCESS.md
└── gap_analysis.md                # Feature completion audit (100% ✅)
```

---

## 9. Data Flow & Communication Patterns

```mermaid
sequenceDiagram
    participant Admin as 👨‍💼 Administrator
    participant Dashboard as React Dashboard
    participant GoAPI as Go Backend
    participant DB as PostgreSQL
    participant Agent as LabAgent (Windows Service)
    participant Client as LabClient (WPF)

    Note over Agent, GoAPI: Persistent mTLS gRPC bidirectional stream

    Agent->>GoAPI: ConnectWorkstation (heartbeat stream)
    GoAPI->>DB: Upsert workstation telemetry
    loop Every 5 seconds
        Agent->>GoAPI: Heartbeat (CPU, RAM, OS, app)
    end

    Admin->>Dashboard: Sign in to Lab Control
    Dashboard->>GoAPI: POST /api/admin/login
    GoAPI->>DB: Verify bcrypt hash + create session

    Admin->>Dashboard: Click "Lock All PCs"
    Dashboard->>GoAPI: POST /api/admin/workstations/command
    GoAPI->>DB: Queue LOCK command for all workstations
    GoAPI-->>Agent: Stream AdminCommand{type: LOCK}
    Agent->>Agent: rundll32.exe user32.dll,LockWorkStation

    Admin->>Dashboard: Click "Push Install Lab-Wide"
    Dashboard->>GoAPI: POST /api/admin/workstations/command
    GoAPI-->>Agent: Stream AdminCommand{type: INSTALL, tool_id: "Git.Git"}
    Agent->>Agent: winget install --id "Git.Git" --exact --silent

    Client->>GoAPI: Login RPC (student ID + password)
    GoAPI->>DB: Verify credentials + fetch active tools
    GoAPI-->>Client: LoginResponse (session, student, tools[])
    Client->>Client: Display tile launcher with approved tools
```

---

## 10. Security Architecture

| Security Layer | Implementation |
|---|---|
| **Transport Encryption** | Mutual TLS 1.3 with private CA; both server and client certificates verified |
| **Password Storage** | bcrypt via PostgreSQL `crypt()` + `gen_salt('bf')` — plaintext never persisted |
| **Session Management** | UUID session tokens, server-side validation on every admin request |
| **Command Allowlisting** | Software installs restricted to validated winget package IDs; no arbitrary shell execution |
| **Certificate Isolation** | Private keys protected via NTFS ACLs: `SYSTEM` + `Administrators` only |
| **Network Segmentation** | Firewall rules restrict gRPC to local subnet; admin API and DB never exposed externally |
| **Kiosk Hardening** | Shell replacement, Task Manager disable, Alt+F4 suppression, zero local admin rights |
| **Audit Trail** | Activity events, sessions, and commands logged with timestamps |

---

## 11. Operational Capabilities Summary

| Capability | Status |
|---|---|
| Student account CRUD (create, read, update, delete) | ✅ Complete |
| Centralized password management with bcrypt | ✅ Complete |
| Real-time workstation monitoring (CPU, RAM, app, status) | ✅ Complete |
| Remote Lock / Logout / Reboot / Shutdown (single + broadcast) | ✅ Complete |
| Remote internet block/unblock via Windows Firewall | ✅ Complete |
| Software catalogue with Add / Remove / Toggle visibility | ✅ Complete |
| Silent lab-wide software deployment via winget | ✅ Complete |
| Mutual TLS with auto-generated PKI | ✅ Complete |
| Zero-touch workstation provisioning (1-click ZIP bundle) | ✅ Complete |
| Full-screen kiosk student shell with tile launcher | ✅ Complete |
| Windows shell replacement + Task Manager suppression | ✅ Complete |
| Remote full workstation uninstall / recovery | ✅ Complete |
| Database backup, restore, and Master PC migration | ✅ Complete |
| VM-based testing workflow | ✅ Complete |

---

## 12. Scale & Deployment

- **Designed for**: 20+ concurrent Windows workstations on a single LAN or VPN
- **Database capacity**: PostgreSQL connection pool of 24 concurrent connections
- **Heartbeat frequency**: Every 5 seconds from each workstation agent
- **Dashboard refresh**: Every 3 seconds for real-time telemetry
- **Online detection**: 30-second heartbeat timeout threshold
- **Certificate validity**: 2-year workstation certificates, reusable CA across Master restarts
- **Deployment model**: Self-contained executables — zero runtime dependencies on client PCs
- **Network modes**: Local LAN (auto-detected IP) or VPN with stable DNS name

---

## 13. Development & Testing

| Area | Tooling |
|---|---|
| Backend tests | `go test ./...` |
| Frontend tests | Vitest (`npm test`) |
| Build validation | `tsc -b && vite build` (admin), `dotnet build` (client) |
| VM testing | Hyper-V / VirtualBox / VMware with bridged networking |
| Database reset | `start-development.ps1 -ResetDatabase` (preserves admin, clears student data) |
| Proto generation | `scripts/generate-proto.ps1` (protoc + Go gRPC plugins) |

---

> **Bottom Line**: This is a production-ready, security-hardened lab management platform that demonstrates full-stack polyglot architecture (Go + C#/.NET + React/TypeScript), real-time distributed systems communication (gRPC streaming with mTLS), cryptographic PKI management, Windows systems programming (services, shell replacement, registry), and infrastructure automation — all integrated into a single, cohesive system managing 20+ endpoints from one dashboard.
