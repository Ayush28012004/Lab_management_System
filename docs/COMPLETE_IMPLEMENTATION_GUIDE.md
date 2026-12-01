# Centralized Lab Management System — Complete Implementation Guide

> **Sequential, step-by-step documentation for deploying, hardening, and operating a centralized 20+ PC computer lab.**

---

## 1. System Architecture Overview

The system implements a centralized hub-and-spoke architecture designed to manage 20+ student workstations from a single Master PC with zero local command-line or manual client administration.

```
                              ┌───────────────────────────────────┐
                              │          MASTER PC (Admin)        │
                              │ ┌───────────────────────────────┐ │
                              │ │ React Admin GUI (:5173)       │ │
                              │ └──────────────┬────────────────┘ │
                              │ ┌──────────────▼────────────────┐ │
                              │ │ Go Backend Server (:8080 HTTP)│ │
                              │ │ gRPC Control Service (:8443)  │ │
                              │ └──────────────┬────────────────┘ │
                              │ ┌──────────────▼────────────────┐ │
                              │ │ PostgreSQL Database (:5432)   │ │
                              │ └───────────────────────────────┘ │
                              └─────────────────┬─────────────────┘
                                                │ Mutual TLS (mTLS)
                    ┌───────────────────────────┼───────────────────────────┐
                    │                           │                           │
          ┌─────────▼─────────┐       ┌─────────▼─────────┐       ┌─────────▼─────────┐
          │  LAB WORKSTATION  │       │  LAB WORKSTATION  │       │  LAB WORKSTATION  │
          │      (PC-01)      │       │      (PC-02)      │       │      (PC-20+)     │
          │ ┌───────────────┐ │       │ ┌───────────────┐ │       │ ┌───────────────┐ │
          │ │ LabClient.exe │ │       │ │ LabClient.exe │ │       │ │ LabClient.exe │ │
          │ │ (Student App) │ │       │ │ (Student App) │ │       │ │ (Student App) │ │
          │ └───────▲───────┘ │       │ └───────▲───────┘ │       │ └───────▲───────┘ │
          │ ┌───────┴───────┐ │       │ ┌───────┴───────┐ │       │ ┌───────┴───────┐ │
          │ │ LabAgent.exe  │ │       │ │ LabAgent.exe  │ │       │ │ LabAgent.exe  │ │
          │ │(Windows Serv.)│ │       │ │(Windows Serv.)│ │       │ │(Windows Serv.)│ │
          │ └───────────────┘ │       │ └───────────────┘ │       │ └───────────────┘ │
          └───────────────────┘       └───────────────────┘       └───────────────────┘
```

### Core Architecture Components
1. **Master PC (Admin Hub)**:
   - **PostgreSQL 16**: Central database storing user identities, workstation inventory, active sessions, tool catalogues, and command queues.
   - **Go Control Service (`backend-go`)**: High-performance backend providing REST endpoints for the Admin GUI and a bi-directional gRPC streaming interface for workstations.
   - **Admin Console (`admin-vite`)**: Fast, responsive React + TypeScript web GUI for centralized management.
2. **Lab Workstations (Client PCs)**:
   - **`LabAgent.exe`**: Windows Service running under `LocalSystem`. Connects to the Master PC over mTLS, streams live telemetry (CPU, RAM, active app), and executes remote administrative commands (lock, reboot, shutdown, winget install, firewall rules).
   - **`LabClient.exe`**: Student login and approved-tool launcher. Runs as a normal Windows application; the default installer does not replace the Windows shell or disable Task Manager.

---

## 2. Hardware & Software Prerequisites

### Master PC (Administrator)
- **Operating System**: Windows 11 (or Windows 10 / Windows Server 2022 / Linux)
- **Hardware**: 4+ CPU cores, 8 GB+ RAM, Gigabit Ethernet adapter
- **Static IPv4 Address**: e.g., `192.168.1.10`
- **Installed Software**:
  - PostgreSQL server on this PC or a reachable PostgreSQL host
  - PostgreSQL command-line tools (`psql`, `pg_dump`, and `pg_restore`)
  - [Go 1.22+](https://go.dev/dl/)
  - [Node.js 20+ & npm](https://nodejs.org/)
  - [.NET 8 SDK](https://dotnet.microsoft.com/download/dotnet/8.0)
  - PowerShell 5.1 or PowerShell 7

Docker Desktop is optional; the repository includes a Docker Compose
PostgreSQL service for isolated development, but the application can use a
locally installed PostgreSQL server.

### Lab Workstations (20+ Client PCs)
- **Operating System**: Windows 11 Pro, Education, or Enterprise (x64)
- **Hardware**: 2+ CPU cores, 4 GB+ RAM, network adapter connected to lab switch
- **Installed Software**:
  - No separate .NET runtime is required; the setup ZIP includes self-contained Windows x64 apps.
  - Windows Package Manager (`winget`) — standard on Windows 11

---

## 3. Step 1: Network & Security Configuration

Workstations must connect to the Master PC over mutual TLS (mTLS). In this model:
- The Master PC possesses a Root Certificate Authority (`ca.crt` + `ca.key`).
- The Master PC presents a server certificate (`server.crt`).
- Each workstation is provisioned with its own unique client certificate (`<hostname>.crt`) signed by the Root CA.

### 1.1 Give the Master a reachable address

For a fixed lab network, use a DHCP reservation or static IP for the Master.
The secure startup script detects the active IPv4 address and refreshes the
server certificate on later starts while preserving the CA. For remote
workstations, use a VPN and a stable private DNS name that resolves to the
Master through that VPN.

### 1.2 Allow Workstation Connections on the Master PC
Allow student workstations to reach only the gRPC control stream on TCP `8443`.
The helper limits the rule to the local subnet and Windows' `Private` network
profile. Run PowerShell as Administrator:

```powershell
Set-Location 'D:\ayush projects\Lab_management_system'
.\scripts\configure-master-network.ps1
```

Do not open port `8080` or use `-Profile Any`; keep the admin dashboard and API
available only from the Master PC during local testing. For VPN testing, replace
`LocalSubnet` in the firewall rule with the specific VPN address range.

Equivalent manual rule:

```powershell
New-NetFirewallRule -DisplayName "Lab Management gRPC 8443" -Direction Inbound -Protocol TCP -LocalPort 8443 -Action Allow -Profile Private -RemoteAddress LocalSubnet
```

---

## 4. Step 2: Setting Up the Master PC Database & Backend

### 2.1 Create and connect to PostgreSQL
For the simplest setup, use the PostgreSQL server installed on the Master PC:

1. In Windows **Services**, make sure `postgresql-x64-<version>` is **Running**.
2. Open pgAdmin. If no server is listed, right-click **Servers** >
   **Register** > **Server**. Give it a name, then on **Connection** enter
   host `localhost`, port `5432`, maintenance database `postgres`, username
   `postgres`, and the password assigned during PostgreSQL installation.
3. In the Browser pane, right-click **Databases** > **Create** > **Database**.
   Enter `Lab_management_system`, set owner to `postgres`, and save. Leave it
   empty; the app creates the schema automatically.
4. In PowerShell at the repository root, run:

   ```powershell
   Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
   .\scripts\start-development.ps1
   ```

5. Press Enter for host `localhost`, port `5432`, database
   `Lab_management_system`, username `postgres`, and SSL mode `disable`.
   Enter the PostgreSQL password when prompted; input is hidden.

The script tests the database connection, applies the schema and default
records, and starts the backend and dashboard. Open `http://localhost:5173`.
The PostgreSQL credentials are only for connecting the app to the database;
the web dashboard uses the separate Lab Management admin login.

If using a different PostgreSQL host or account, enter those connection
details at the prompts. The account must own the application database or have
permission to create tables and records. For remote or hosted PostgreSQL,
select the SSL mode required by that server.

Docker Desktop is not required. To use the optional Docker Compose database
instead:

```powershell
docker compose -f docker\docker-compose.yml up -d postgres
```

The Docker Compose service listens on port `5433` and uses the development
credentials `postgres` / `postgres`; enter those values at the startup prompts.
Do not use the sample password outside local development.

### 2.2 Run the Go Control Service manually
The recommended `start-development.ps1` command above handles the database
connection, schema setup, and dashboard startup. If starting the backend
manually, securely enter the database credentials first:

```powershell
. .\scripts\postgresql.ps1
$env:DATABASE_URL = Read-LabDatabaseUrl
$env:GRPC_LISTEN_ADDRESS = "0.0.0.0:8443"
$env:HTTP_LISTEN_ADDRESS = "0.0.0.0:8080"

# TLS Certificates (for production lab deployment):
$env:TLS_CERT_FILE = "..\certs\server.crt"
$env:TLS_KEY_FILE = "..\certs\server.key"
$env:TLS_CLIENT_CA_FILE = "..\certs\ca.crt"
$env:TLS_CLIENT_CA_KEY_FILE = "..\certs\ca.key"

# Path to compiled binaries for workstation provisioning:
$env:LAB_AGENT_EXECUTABLE = "..\client-dotnet\publish\LabAgent\LabAgent.exe"
$env:LAB_CLIENT_EXECUTABLE = "..\client-dotnet\publish\LabClient\LabClient.exe"

Set-Location .\backend-go
go run .\cmd\master
```

For local-only development, run `.\scripts\start-development.ps1` from the
repository root. For lab use, run `.\scripts\start-secure.ps1` instead. It
prompts for connection details when `DATABASE_URL` is unset, applies the
schema when needed, and starts the backend and dashboard with TLS enabled.
The secure command automatically creates or reuses the CA and server
certificate, trusts the CA for the current Windows user, publishes the
workstation programs, and prepares the private bundle folder. Run it each
time you start the Master; it preserves the CA between starts.

If the Master uses a stable VPN DNS name, pass it explicitly:

```powershell
.\scripts\start-secure.ps1 -MasterHttpUrl 'https://labmaster.example.internal:8080'
```

Do not expose PostgreSQL or admin port `8080` to the Internet. Allow student
workstations to reach gRPC port `8443` only through the private network or
VPN.

### 2.3 Move the database to another Master PC
Changing database credentials selects a database; it does not move records.
On the source Master, create a backup, securely transfer it, and restore into
an empty database on the destination Master:

```powershell
.\scripts\backup-database.ps1 -OutputPath 'D:\secure-backups\lab-management.dump'
# On the destination, create an empty database first:
.\scripts\restore-database.ps1 -BackupPath 'D:\secure-backups\lab-management.dump'
```

The restore script refuses to run against a database containing user objects.
Backups include student and administrator records and password hashes; protect
them as confidential files. If a restore fails partway through, discard and
recreate the target database before trying again.

To change Master PCs, restore this backup to the new Master's empty database,
configure secure mode for its private-network or VPN address, and use its
dashboard to issue a fresh bundle for every workstation hostname. Run
`Install-LabAgent.cmd` as Administrator on each workstation; the installer
replaces the old client/service certificates and Master address without
reinstalling Windows or clearing student records. A new CA requires fresh
bundles on all workstations. Keep the old Master online until they reconnect,
and do not expose PostgreSQL or admin HTTP port `8080` to the public Internet.

---

## 5. Step 3: Setting Up the Master Admin GUI

The Admin GUI is a modern web application that allows the instructor or lab administrator to manage students, deploy software, toggle tools, monitor real-time workstation status, and broadcast commands.

### 5.1 Install Dependencies & Start the Admin UI
Open a second PowerShell terminal:

```powershell
Set-Location 'D:\ayush projects\Lab_management_system\admin-vite'
npm install
npm run dev -- --host 127.0.0.1
```

### 5.2 Log In to the Admin Console
1. On the Master PC, open a browser and navigate to `http://localhost:5173`.
   Keep the development admin UI local; do not expose port `5173` to student
   workstations or the Internet.
2. Sign in with the Master credentials:
   - **Administrator ID**: `admin`
   - **Password**: the password chosen in the startup prompt (minimum 12 characters)
3. Click **Sign in to Lab Control**.
4. Before provisioning student PCs, open **Master Credentials & Recovery**,
   configure an authenticator app, and verify a current six-digit code.

---

## 6. Step 4: Compiling Client Binaries

Secure startup automatically publishes `LabAgent` and `LabClient` as
self-contained Windows x64 apps before enabling workstation provisioning.
Student PCs do not need a separate .NET runtime.

In PowerShell:
```powershell
Set-Location 'D:\ayush projects\Lab_management_system'
.\scripts\publish-workstation.ps1
```

The binaries are published to the directories used by the bundle endpoint:
- `LabAgent.exe`
- `LabClient.exe`
- .NET runtime files and application dependencies for both apps.

---

## 7. Step 5: Provisioning Lab Client Workstations

Repeat this step for each of the 20+ workstations in the computer lab (e.g., `LAB-PC-01`, `LAB-PC-02`, ..., `LAB-PC-25`).

### 7.1 Generate Workstation Provisioning Bundle
1. Open the Admin GUI at `http://localhost:5173`.
2. Scroll to the **Provisioning** section.
3. Enter the exact Windows computer name of the client workstation (e.g. `LAB-PC-01`).
4. Click **Download Setup Bundle (.zip)**.
5. The Master PC dynamically:
   - Generates an RSA key pair.
   - Issues a cryptographic client certificate signed by the Master Root CA for that specific hostname.
   - Packages `ca.crt`, `<hostname>.crt`, `<hostname>.key`, the self-contained `LabAgent` and `LabClient` binaries, `setup-lab-agent.ps1`, and the one-click `Install-LabAgent.cmd` launcher into `LAB-PC-01-lab-agent.zip`. The Master gRPC address is embedded in the installer.
   - Returns `LAB-PC-01-lab-agent.zip` to the browser. Set the browser's default download location to the repository-root `student pc bundles` folder.

### 7.2 Run Provisioning on the Client PC
1. Copy `LAB-PC-01-lab-agent.zip` to the target workstation via USB drive or network share.
2. Extract the ZIP anywhere and double-click `Install-LabAgent.cmd`.
3. Approve the Windows Administrator prompt.
4. Use Windows 11 Education or Enterprise and keep a separate local Windows
   Administrator account available for recovery. The installer checks Master
   TCP reachability before replacing the old installation, copies application
   files to `C:\ProgramData\LabManagement`, starts the agent service, enables
   Shell Launcher, and applies the kiosk configuration as LocalSystem.
5. After setup succeeds, the installer restarts the PC. LabClient opens as the
   kiosk shell and students sign in with credentials created by the Master.

For disposable testing only, run `setup-lab-agent.ps1 -TestMode` from an elevated PowerShell window:
   ```powershell
   Set-Location 'C:\Temp\Setup'
   .\setup-lab-agent.ps1 -TestMode
   ```

### 7.3 What `setup-lab-agent.ps1` Automatically Performs:
- Installs all binaries to `C:\ProgramData\LabManagement\`.
- Stores certificates in `C:\ProgramData\LabManagement\certs\`.
- Configures system environment variables (`MASTER_CA_FILE`, `WORKSTATION_CERT_FILE`, `WORKSTATION_KEY_FILE`, `MASTER_GRPC_ADDRESS`).
- Registers and starts the Windows Service `LabManagementAgent` with automatic startup.
- Enables Windows Shell Launcher and applies its CSP as LocalSystem, with Explorer as the default shell for non-kiosk accounts.
- Uses the generated standard kiosk account for LabClient auto-logon; grants it read/execute access to the apps and read access to its workstation certificate.
- Leaves the existing Windows Administrator account and password unchanged for local recovery.
- Restarts the PC after successful setup to activate the kiosk shell.

Use **Full Revert** on an online workstation's Master dashboard card to remove
the agent service, kiosk policy/account, certificates, and installed files. The
action requires an authenticated administrator, cannot be broadcast, restarts
to normal Windows sign-in, and preserves student records on the Master.

---

## 8. Step 6: Hardening & Sandbox Verification

The student account uses LabClient as its Shell Launcher shell; Explorer stays
the default for non-kiosk accounts, including the existing local Administrator
recovery account. Student credentials are authenticated online against the
Master and do not create or change Windows user passwords.

1. **Verify kiosk startup**: After the required restart, the device opens the
   LabClient student sign-in.
2. **Verify workstation registration**: The workstation appears online in the Master dashboard after its agent service connects.
3. **Verify student authentication**: A Master-issued student account signs in; the Master admin account is rejected by student login.
4. **Verify teacher exit**: Online Master credentials allow sign-out to Windows sign-in; offline credentials do not authorize exit.
5. **Verify isolated storage**:
   - The "Temp Files Space" tile directs the student strictly to `%TEMP%\LabStudent_<id>`, preventing direct access to administrative directories.

---

## 9. Step 7: Identity & User Management

All identity management is centralized on the Master PC.

### 9.1 Creating Student Accounts
1. In the Admin GUI, go to **Account Provisioning**.
2. Enter the student's ID (e.g. `2026-CS-01`), Full Name (`Alice Smith`), and an initial password.
3. Click **Create Student Account**.
4. The student credentials are immediately valid on any registered workstation in the lab.

### 9.2 Resetting a Student Password
1. Under **Active Directory** in the Admin GUI, find the student.
2. Click **Reset Password**.
3. Enter the new password and click **Save**. The student can now sign in with their new password immediately.

### 9.3 Deleting a Student Account
1. Locate the student in the list.
2. Click **Delete**. Confirm the prompt. The account and active sessions are revoked instantly.

---

## 10. Step 8: Tool Catalogue Management & Push Deployment

Software is governed by the principle: **Installed ≠ Activated**.

### 10.1 Adding a New Tool to the Catalogue
1. In the Admin GUI, scroll to **Tool Catalogue & Tiles**.
2. In the **Add Tool to Catalogue** form:
   - **Display Name**: The human-readable tile label (e.g. `Python 3.12` or `Git for Windows`).
   - **Launch Command**: The command or executable path on the client (e.g. `python` or `git-bash.exe`).
   - **Install Command**: The Winget package identifier (e.g. `Python.Python.3.12` or `Git.Git`).
3. Click **+ Add to Catalogue**.

### 10.2 Toggling Tool Visibility (Tiles)
- In the **Available Tools** grid, click **Activate** or **Deactivate** next to any tool.
- When **Active (Visible)**: The tool tile appears on every student's login screen upon sign-in.
- When **Inactive (Hidden)**: The tile is hidden from students even if the software is physically installed on the PC.

### 10.3 Pushing Software Installs Lab-Wide
To install software silently across all 20+ PCs without manual CLI or SSH:
1. In the **Scale & Broadcast** panel:
2. Select the tool from the **Deploy to All PCs** dropdown (or enter a package ID).
3. Click **🚀 Push Install Lab-Wide**.
4. The Master PC queues an `install` command for every workstation in the database.
5. On each workstation, `LabAgent` executes:
   ```cmd
   winget.exe install --id "<package_id>" --exact --silent --accept-source-agreements --accept-package-agreements
   ```
6. The software installs in the background without user intervention.

---

## 11. Step 9: Day-to-Day Monitoring & Lab-Wide Operations

### 11.1 Real-Time Telemetry
The **Connected Workstations** section displays live data refreshed every 3 seconds:
- **Status**: Online / Offline indicator.
- **Signed-in Student**: Displays the active student ID and name.
- **Foreground Application**: The application the student currently has open.
- **CPU & Memory Utilization**: Real-time percentage bars.
- **Last Heartbeat**: Time of the latest check-in from `LabAgent`.

### 11.2 Instant 1-Click Broadcast Controls
The **Scale & Broadcast** control bar provides lab-wide instantaneous control:
- 🔒 **Lock All PCs**: Instantly locks all workstation screens.
- 🚪 **Log Out All**: Logs out all active student sessions.
- 🔄 **Reboot All**: Reboots all 20+ PCs in 5 seconds (`shutdown /r /t 5`).
- ⚡ **Shutdown All**: Shuts down all PCs at the end of the lab session (`shutdown /s /t 5`).
- 🚫 **Block Internet All**: Enforces a Windows Firewall rule blocking all outbound internet traffic on all workstations simultaneously.
- 🌐 **Unblock Internet All**: Removes the firewall block rule, restoring internet access.

---

## 12. Step 10: Master-Controlled Workstation Revert

Use **Full Revert** on the online workstation's card in the Master dashboard
and confirm. The service removes the Shell Launcher policy, disables the
generated kiosk account, removes the service/certificates/files, and restarts
to normal Windows sign-in. Master-side student/workstation records are
preserved.

---

## 13. Step 11: Single-PC Virtualized Testing (VMs)

You can test the entire 20-PC lab on a single computer using virtualization (Hyper-V, VirtualBox, or VMware Workstation):

1. **Configure a Virtual Switch**: Create a "Bridged" or "Host-Only" virtual network switch.
2. **Create a Windows 11 VM**: Install Windows 11 and assign the hostname `LAB-PC-01`.
3. **Install .NET 8 Desktop Runtime** inside the VM.
4. **Provision the VM**:
   - Download the provisioning bundle for `LAB-PC-01` from the Master PC.
   - Double-click `Install-LabAgent.cmd` inside the VM and approve the Administrator prompt.
5. **Verify**:
   - Observe `LAB-PC-01` appear as **online** in the Master Admin GUI.
   - Log in as a student in the VM.
   - Trigger **Lock**, **Block Internet**, and **Reboot** from the Master GUI to verify instantaneous control.

---

## 14. Verification & Testing Checklist

| Test Item | Expected Result | Verified |
|---|---|:---:|
| **Admin Login** | Log in with `admin` and the password chosen during startup opens the control center. | — |
| **Student Enrollment** | New student account created and appears in list. | ✅ |
| **Password Reset** | Password changed in GUI; student logs in with new password. | ✅ |
| **Account Deletion** | Deleted student can no longer sign in. | ✅ |
| **Tool Catalogue Add** | Adding a tool displays it in the catalogue. | ✅ |
| **Tool Activation Toggle** | Toggling active status updates client tiles on next login. | ✅ |
| **Workstation Registration** | Setup bundle downloads with valid certificates. | ✅ |
| **Client Heartbeat** | Client PC shows "online" with live CPU/RAM stats. | ✅ |
| **Education Kiosk Setup** | Windows 11 Education/Enterprise configures Shell Launcher, restarts, and shows the LabClient student sign-in. | — |
| **Tool Tile Launch** | Clicking VS Code tile launches `code.exe`. | ✅ |
| **Temp Workspace** | Clicking Temp Workspace tile opens isolated folder. | ✅ |
| **Student Logout** | Clicking Log Out resets client shell to login screen. | ✅ |
| **Lab-Wide Lock** | "Lock All" locks all PC screens simultaneously. | ✅ |
| **Lab-Wide Internet Block** | "Block Internet All" drops web browsing on all PCs. | ✅ |
| **Silent Push Install** | "Push Install Lab-Wide" triggers silent Winget installation. | ✅ |
