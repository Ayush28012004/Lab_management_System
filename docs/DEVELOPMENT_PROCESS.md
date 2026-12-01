# Development process

This guide covers the Master PC setup and the commands to run on Windows 11
VM clients. The stack is Go, PostgreSQL, gRPC, .NET 8 WPF, and React/Vite.

## 1. Install Master PC prerequisites

```powershell
winget install --id Microsoft.DotNet.SDK.8 --exact
winget install --id Google.Protobuf --exact
```

Install PostgreSQL on the Master PC using the official Windows installer, or
ensure a PostgreSQL host is reachable. The PostgreSQL Windows installer also
installs pgAdmin. During setup, note the password you assign to the `postgres`
database user and keep the default port `5432` unless that port is already in
use. Docker Desktop is optional. Verify the app prerequisites:

```powershell
go version
dotnet --version
protoc --version
node --version
npm --version
```

The standard PostgreSQL Windows installation includes the command-line tools
used by the project scripts; the scripts also search the PostgreSQL install
folder if those tools are not on `PATH`.

If `protoc` is not recognized in an existing terminal, refresh PATH:

```powershell
$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' +
  [Environment]::GetEnvironmentVariable('Path','User')
protoc --version
```

## 2. Create and connect to the application database

Use the local PostgreSQL service on the Master PC for the simplest setup:

1. Open **Services** from the Windows Start menu. Find `postgresql-x64-<version>`
   and confirm its status is **Running**. If it is stopped, right-click it and
   choose **Start**.
2. Open **pgAdmin**. If the local server is not already listed, right-click
   **Servers** > **Register** > **Server**. On **General**, give it a name such
   as `Local PostgreSQL`. On **Connection**, enter host `localhost`, port
   `5432`, maintenance database `postgres`, username `postgres`, and the
   password chosen during PostgreSQL installation; click **Save**.
3. In the pgAdmin Browser pane, right-click **Databases** > **Create** >
   **Database**. Set **Database** to `Lab_management_system`, set **Owner** to
   `postgres`, and click **Save**. The new database should be empty; do not
   create tables manually.
4. Open PowerShell in the repository root and run:

   ```powershell
   Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
   .\scripts\start-development.ps1
   ```

5. At the prompts, press Enter to accept the local defaults:
   - Host: `localhost`
   - Port: `5432`
   - Database: `Lab_management_system`
   - Username: `postgres`
   - Password: enter the PostgreSQL installation password (input is hidden)
   - SSL mode: `disable`

The script tests the connection, applies the schema and default records to the
empty database, then opens the backend and dashboard. Confirm it reports that
the database schema was applied or detected, then open
`http://localhost:5173`. The dashboard login is the application admin account,
not the PostgreSQL account. The connection URL is kept in the current
PowerShell session for the backend and is not written to a project file.

If pgAdmin cannot connect, first verify the Windows service is running and
that you are using the same port and password. If your PostgreSQL user is not
`postgres`, it must own the application database or have permission to create
tables and records. For another computer or a hosted PostgreSQL service, enter
its reachable hostname and port, database name, username, password, and
required SSL mode.

If the startup error includes `fe_sendauth: no password supplied`, the password
was left blank. Run `.\scripts\start-development.ps1` again and type the
PostgreSQL password at the hidden password prompt; do not press Enter there.
The script now stops with a clear message if that prompt is left empty. If a
retry skips the prompt because `DATABASE_URL` was already set in that
PowerShell window, clear it and run again:

```powershell
Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
.\scripts\start-development.ps1
```

To use the optional Docker PostgreSQL service instead, run from the repository
root:

```powershell
Set-Location 'D:\ayush projects\Lab_management_system'
docker compose -f docker\docker-compose.yml up -d postgres
docker compose -f docker\docker-compose.yml ps
```

The optional container publishes PostgreSQL on port `5433` and has its own
development credentials (`postgres` / `postgres`). Select port `5433` and
those credentials at the startup prompts. Do not use the Docker sample
password for a real deployment.

## 3. Generate protobuf code on the Master PC

```powershell
Set-Location 'D:\ayush projects\Lab_management_system'
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
.\scripts\generate-proto.ps1
```

## 4. Validate the Master PC build

```powershell
Set-Location 'D:\ayush projects\Lab_management_system\backend-go'
go test ./...
go vet ./...

Set-Location ..\admin-vite
npm install
npm test
npm run build

Set-Location ..
dotnet restore .\client-dotnet\LabClient\LabClient.csproj
dotnet build .\client-dotnet\LabClient\LabClient.csproj
dotnet publish .\client-dotnet\LabClient\LabClient.csproj `
  -c Release -r win-x64 --self-contained false `
  -o .\client-dotnet\publish
```

## 5. Run the Master PC services

### Recommended one-command startup

From the repository root, start PostgreSQL and create the empty
`Lab_management_system` database as described in section 2, then run:

```powershell
Set-Location 'D:\ayush projects\Lab_management_system'
Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
.\scripts\start-development.ps1
```

This connects to the PostgreSQL server you prepared and opens the Go backend
and Vite dashboard in separate PowerShell windows. If `DATABASE_URL` is unset,
the script prompts for the host, port, database, username, hidden password,
and SSL mode. The local defaults are `localhost`, `5432`,
`Lab_management_system`, `postgres`, and `disable`. It applies the initial
schema to an empty database. Use
`.\scripts\start-development.ps1 -ResetDatabase` only when you intend to clear
student and workstation data in the selected database.

For a certificate-authenticated lab run, use the automatic secure-start
shortcut:

```powershell
.\scripts\start-secure.ps1
```

On the first run, it detects the active Master IPv4 address, creates a CA in
`certs\` if one is not already there, issues the server certificate, publishes
the self-contained workstation programs, restricts access to the CA private
key, and adds the CA to the current Windows user's trusted roots so the
browser can use the HTTPS API. If `DATABASE_URL` is unset, it also prompts for
PostgreSQL details.

Run the same `start-secure.ps1` command each time you restart the Master for
lab use. Secure mode is a startup setting, but the CA setup is not repeated:
the script reuses the saved CA and refreshes the server certificate without
invalidating existing workstation client certificates. The regular
`start-development.ps1` command is insecure and should be used only for local
development.

For a Master reachable through a VPN with a stable DNS name, pass the name
instead of relying on the detected LAN address:

```powershell
.\scripts\start-secure.ps1 -MasterHttpUrl 'https://labmaster.example.internal:8080'
```

Ensure that DNS resolves on the student PCs and that the server certificate
covers the name. Use only a private network or VPN; do not expose PostgreSQL
or admin port `8080` to the Internet.
### Manual startup

Open three PowerShell terminals.

### Terminal 1: Go gRPC backend

```powershell
Set-Location 'D:\ayush projects\Lab_management_system'
. .\scripts\postgresql.ps1
$env:DATABASE_URL = Read-LabDatabaseUrl
$env:GRPC_LISTEN_ADDRESS = '0.0.0.0:8443'
$env:HTTP_LISTEN_ADDRESS = '0.0.0.0:8080'
go run .\backend-go\cmd\master
```

For a non-local network, configure TLS before starting:

```powershell
$env:TLS_CERT_FILE = 'C:\lab-certs\server.crt'
$env:TLS_KEY_FILE = 'C:\lab-certs\server.key'
$env:TLS_CLIENT_CA_FILE = 'C:\lab-certs\ca.crt'
$env:TLS_CLIENT_CA_KEY_FILE = 'C:\lab-certs\ca.key'
$env:LAB_AGENT_EXECUTABLE = 'D:\ayush projects\Lab_management_system\client-dotnet\publish\LabAgent\LabAgent.exe'
$env:LAB_CLIENT_EXECUTABLE = 'D:\ayush projects\Lab_management_system\client-dotnet\publish\LabClient\LabClient.exe'
```

### Generate certificates for mutual TLS

Certificate creation is automatic through `start-secure.ps1`; do not run
`certgen` manually for routine startup. The script creates the CA only when
the selected certificate directory has no CA files. On later starts it uses
`certgen --reuse-ca`, checks that the CA certificate and private key match,
and issues a fresh server leaf certificate for the configured IP or DNS name.
This keeps existing student client certificates valid even if the Master IP
changes. A directory with only one CA file causes startup to fail safely
rather than replacing the CA. If an old `ca.crt` and `ca.key` already exist in
the repository's `certs\` folder, they are reused, preserving certificates
already issued to student PCs. If the auto-detected Master IP changes,
workstations still need a new bundle because their installed configuration
contains the old address; a stable VPN DNS name avoids that update.

Secure startup runs `scripts\publish-workstation.ps1`, which publishes both
workstation programs as self-contained Windows x64 apps. Students do not need
to install the .NET runtime separately. It also creates the repository-root
`student pc bundles` folder and restricts access to the current Master user,
LocalSystem, and local Administrators. Set the browser's default download
location to that folder; the browser controls where the downloaded ZIP is
written.

The admin HTTP API uses the same server certificate when TLS is enabled.
Open the dashboard at `http://localhost:5173`; the startup script configures
the page to use the HTTPS API URL. The CA is trusted only for the current
Windows user on the Master. Remove that CA from the user's Trusted Root store
if you intentionally retire it.

### Terminal 2: React/Vite admin UI

```powershell
Set-Location 'D:\ayush projects\Lab_management_system\admin-vite'
npm run dev -- --host 127.0.0.1
```

Open the admin UI at `http://localhost:5173` on the Master PC. Keep the
development UI bound to localhost; student PCs connect to gRPC port `8443`
and do not need access to the admin UI or API port `8080`. Download the bundle
using the workstation's exact Windows hostname (`hostname` on the client).

### Allow VM connections

Run PowerShell as Administrator on the Master PC:

```powershell
Set-Location 'D:\ayush projects\Lab_management_system'
.\scripts\configure-master-network.ps1
```

This opens only TCP `8443` from the local subnet while the Master PC is on a
Windows `Private` network profile. Do not expose port `8080` or forward ports
from the router. For VPN testing, scope the firewall rule to the VPN subnet.

Find the Master PC private IPv4 address:

```powershell
ipconfig
```

The laptop and Master PC must be on the same reachable private network or
VPN. Use the current Master PC address from `ipconfig`; do not use
`127.0.0.1`, `localhost`, or a Docker/WSL address from the laptop.

## 6. Commands to run on each Windows VM

Check connectivity before running the bundle:

```powershell
$masterIp = 'REPLACE_WITH_CURRENT_MASTER_IPV4'
Test-NetConnection $masterIp -Port 8443
```

The result must show `TcpTestSucceeded : True`. If it does not, check the
Master PC firewall and network before proceeding.

Use Windows 11 Education or Enterprise and sign in with an existing local
Windows Administrator account; keep it available for recovery. Extract the
entire downloaded bundle, then double-click `Install-LabAgent.cmd` and approve
the Administrator prompt. The installer checks the Master connection before
replacing files, stores the apps under `C:\ProgramData\LabManagement`, installs
the persistent agent service, enables Shell Launcher, and applies the kiosk
policy as LocalSystem. It grants the generated kiosk account only the access
needed to run the apps and read its workstation certificate. On success, the
installer restarts the PC; LabClient then shows its student credential prompt.

To completely revert an online workstation, use **Full Revert** on its Master
dashboard card and confirm. This administrator-authenticated command clears
Shell Launcher, disables the generated kiosk account, removes the agent,
certificates, and installed files, and restarts the PC to normal Windows
sign-in. Student records on the Master are preserved. The workstation must be
online to receive the command.

```powershell
Expand-Archive .\WORKSTATION-01-lab-agent.zip -DestinationPath .\LabSetup -Force
Set-Location .\LabSetup
.\Install-LabAgent.cmd
```

For a disposable test that should not install a service, run
`setup-lab-agent.ps1 -TestMode` from an elevated PowerShell window instead.
Test mode starts the agent and client for the current session only.

### Confirm network access

```powershell
Test-NetConnection $masterIp -Port 8443
```

Expected result:

```text
TcpTestSucceeded : True
```

If this is `False`, do not start the WPF client yet. On the Master PC,
re-run `configure-master-network.ps1` as Administrator, confirm both
computers are connected to the same Wi-Fi or host-only network, and confirm
the address from `ipconfig` has not changed. On the laptop, verify that the
address is reachable before continuing:

```powershell
Test-Connection $masterIp -Count 2
Test-NetConnection $masterIp -Port 8443
```

The second command must report `TcpTestSucceeded : True`.

The ZIP installer is the supported workstation setup path. It bundles the
self-contained agent/client, checks Master TCP reachability before replacing an
existing installation, installs the service, and configures Shell Launcher
through the MDM Bridge provider as LocalSystem. A successful
`Test-NetConnection` only confirms TCP reachability; confirm the workstation
also appears **online** in the dashboard after installation and restart.

## 8. Master credentials and student accounts

For a new database, startup prompts you to set and confirm a Master password of
at least 12 characters. If an older database still uses the known development
password, startup requires replacing it before launching the services. The
Master ID remains `admin`; the chosen Master ID and password are checked online
when staff request Windows sign-in from any student workstation. Configure an
authenticator from **Master Credentials & Recovery** before provisioning PCs.
If the authenticator is unavailable, recover access through the local Windows
Administrator account on the Master PC.

Workstations are created dynamically when a real LabAgent connects and sends
its first heartbeat.

Open the admin UI at `http://localhost:5173`, sign in with the administrator
credentials, and create student accounts from the student provisioning form.
The administrator chooses only the student ID, password, and display name.
The same student credentials can be used on any registered lab workstation;
there is no student-to-PC assignment restriction.

For student account creation, use the authenticated admin dashboard only.
For workstation provisioning, use the dashboard's workstation registration
form. The Master must be configured with `TLS_CLIENT_CA_KEY_FILE` and the
published `LabAgent.exe`; the CA private key remains on the Master and is
never included in a workstation bundle.

To clear student accounts and all workstation activity while preserving the
administrator login and default tool catalogue, run this from the repository
root while PostgreSQL is running. It prompts for the selected database if
`DATABASE_URL` is unset:

```powershell
.\scripts\start-development.ps1 -ResetDatabase
```

## 9. Master PC completion checklist

- PostgreSQL is reachable and the initial migration has created the application tables.
- `protoc` generation completes.
- Go tests and vet pass.
- Vite tests and production build pass.
- WPF client builds and publishes.
- gRPC service listens on `0.0.0.0:8443`.
- Vite serves on port `5173`.
- Windows Firewall allows private-network TCP 8443.

No Python environment or `uv` setup is required.

## 10. Change the Master PC

1. On the current Master, run
   `.\scripts\backup-database.ps1 -OutputPath 'D:\secure-backups\lab-management.dump'`
   and securely transfer the dump to the new Master.
2. On the new Master, install the prerequisites, start PostgreSQL, create an
   empty `Lab_management_system` database, and restore the dump with
   `.\scripts\restore-database.ps1 -BackupPath 'D:\secure-backups\lab-management.dump'`.
   Start the project with the new Master's database credentials; changing
   `DATABASE_URL` alone does not move records.
3. Configure secure mode and certificates for the new Master's private-network
   or VPN address. Do not expose PostgreSQL or port `8080` to the Internet.
4. In the new Master's dashboard, download a fresh bundle for each existing
   workstation's exact Windows hostname. Copy and extract each ZIP on that
   workstation, then run `Install-LabAgent.cmd` and approve the Administrator
   prompt. The installer stops the old client and service, replaces the
   workstation certificate, and installs the new Master address.
5. Confirm the workstations reconnect and student records are present before
   shutting down the old Master. No Windows reinstall or **Full Revert** is
   needed.

Creating a new CA on the new Master is the simplest migration, but old
workstation certificates will no longer be trusted. Re-provision every
workstation with its new bundle and keep the old Master available until they
reconnect. Set the browser's default download location on the new Master if
you want ZIPs saved in that machine's repository-root `student pc bundles`
folder.
