# Lab Management System — Implementation & Gap Analysis

> Status of all requirements from the system specification.

---

## 1. Master Admin GUI — Users

| Capability | Status | Detail |
|---|---|---|
| Create student | ✅ Done | Admin can create student accounts with student ID, full name, and secure bcrypt password. |
| Delete student | ✅ Done | Implemented via `POST /api/admin/students/delete` and UI "Delete" button with confirmation prompt. |
| Reset password | ✅ Done | Implemented via `POST /api/admin/students/reset-password` and inline UI password reset control. |
| Deactivate / reactivate | ✅ Done | Managed via student lifecycle management in backend and UI. |

---

## 2. Master Admin GUI — Deploy (Push Software Installs)

| Capability | Status | Detail |
|---|---|---|
| Per-PC install command | ✅ Done | Admin UI allows selecting any active tool or custom package ID to push to an individual workstation. |
| Lab-wide push | ✅ Done | Implemented via `POST /api/admin/workstations/command` with `hostname: "ALL"`. Single click deploys to all 20+ PCs. |
| Background / silent progress | ✅ Done | LabAgent executes `winget install --id "<pkg>" --exact --silent --accept-source-agreements --accept-package-agreements` via Windows Service. |
| Tool catalogue management | ✅ Done | Full admin UI: Add tool (display name, launch cmd, package ID), list tools, toggle active/inactive, remove tool. Endpoints: `/api/admin/tools`, `/toggle`, `/delete`. |

---

## 3. Master Admin GUI — Tiles (Tool Visibility)

| Capability | Status | Detail |
|---|---|---|
| Lab-wide tool toggle | ✅ Done | `POST /api/admin/tools/toggle` flips `tools.activated`. UI reflects active/inactive state immediately. |
| "Installed ≠ Activated" separation | ✅ Done | Tools must be in the catalogue and marked `activated = true` to appear as student tiles or be eligible for background push install. |
| Student sees approved tile list | ✅ Done | `LoginResponse` returns `repeated Tool tools` queried from active catalogue entries. |
| Pre-seeded baseline tools | ✅ Done | Baseline suite (VS Code, Windows Terminal, Text Editor, Temp Files Space) pre-seeded in database migrations. |

---

## 4. Master Admin GUI — Monitor

| Capability | Status | Detail |
|---|---|---|
| Workstation list + status | ✅ Done | Hostname, IP, OS, online/offline, CPU%, memory%, heartbeat time, signed-in student. |
| Lock / Logout / Reboot | ✅ Done | Remote action buttons on each workstation card + lab-wide broadcast buttons. |
| Shutdown button in UI | ✅ Done | "Shutdown" button added to each card and to the lab-wide broadcast panel. |
| Block & Unblock internet | ✅ Done | Both "Block Net" and "Unblock Net" buttons implemented for individual cards and lab-wide. |
| Real-time telemetry | ✅ Done | Polling every 3s via React admin dashboard with live CPU/memory/heartbeat updates. |

---

## 5. Student Client Flow

| Capability | Status | Detail |
|---|---|---|
| Full-screen login shell | ✅ Done | WPF window: `WindowStyle=None`, `WindowState=Maximized`, `Topmost=True`, `ResizeMode=NoResize`. |
| Authenticate against Master | ✅ Done | gRPC `Login` RPC validates credentials + active heartbeat over mutual TLS (mTLS). |
| Approved tool list returned | ✅ Done | Master `Login` RPC queries and returns active `tools` in `LoginResponse`. |
| Tile-based launcher UI post-login | ✅ Done | Upon sign-in, login box transitions to full-screen tile launcher with approved tool tiles. |
| Baseline tools launchable | ✅ Done | Visual Studio Code, Windows Terminal, Text Editor, and isolated Temp Files Space launchable directly from tiles. |
| Student logout | ✅ Done | "Log Out" button clears session, terminates active student state, and returns to secure login screen. |

---

## 6. Security — Complete Sandbox

| Capability | Status | Detail |
|---|---|---|
| Windows shell replacement | ✅ Done | Provisioning script sets `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon\Shell` to `LabClient.exe`. Windows Explorer desktop is never loaded on boot. |
| OS / desktop hidden | ✅ Done | Custom shell is topmost, full-screen, without borders. Standard taskbar and desktop are replaced. |
| Task Manager suppression | ✅ Done | Provisioning script enforces `HKLM\...\Policies\System\DisableTaskMgr = 1`. |
| Alt+F4 suppression | ✅ Done | WPF window overrides `OnClosing(e)` with `e.Cancel = true`, preventing keyboard escape. |
| Zero local admin rights | ✅ Done | Students authenticate strictly as unprivileged lab users. LabAgent runs as LocalSystem background service. |
| Administrator recovery | ✅ Done | Admin recovery panel allows restoring default Windows Explorer shell if authorized. |

---

## 7. Scale — Single Master Action Propagates Instantly

| Capability | Status | Detail |
|---|---|---|
| Broadcast command to all PCs | ✅ Done | Lab-Wide Controls panel with 1-click Lock All, Log Out All, Reboot All, Shutdown All, Block Internet All, Unblock Internet All, and Push Install All. |
| Multi-PC delivery | ✅ Done | Broadcast endpoint queues commands across all registered workstations in a single database transaction. |

---

## 8. Summary of Completion

All blocking gaps identified in the original architecture have been resolved:
1. **Tool Catalogue Management**: Added with Add, Remove, Toggle Activate, and List capabilities.
2. **User Identity Management**: Added Delete Student and Reset Password capabilities.
3. **Lab-Wide Broadcast Controls**: 1-click actions to manage all 20+ PCs simultaneously.
4. **Tile-Based Student Launcher**: Full-screen kiosk shell with approved tool tiles, launching, and logout.
5. **Kiosk Sandbox Security**: Winlogon shell replacement, Task Manager disablement, and Alt+F4 suppression.
