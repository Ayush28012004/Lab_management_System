# Lab Management System

This repository contains only the target stack:

- **Master backend:** Go (gRPC + HTTP REST)
- **Database:** PostgreSQL
- **Transport:** gRPC with mutual TLS (mTLS) configuration
- **Student client:** .NET 8 WPF custom shell & background Windows Service
- **Admin UI:** React + TypeScript + Vite

> 📖 **Looking to deploy the system?** See the step-by-step [Complete Implementation Guide](docs/COMPLETE_IMPLEMENTATION_GUIDE.md).

## Repository layout

```text
backend-go/
  cmd/master/       gRPC server and HTTP admin API entry point
  internal/         PostgreSQL store, HTTP handlers, gRPC transport
  migrations/       PostgreSQL schema and baseline tool seeding
  proto/            shared gRPC contract
client-dotnet/
  LabClient/        .NET 8 WPF student custom shell & tile launcher
  LabAgent/         .NET 8 background Windows Service (telemetry, remote execution)
admin-vite/
  src/              React/TypeScript admin UI with tool catalog & broadcast
docker/
  docker-compose.yml Optional PostgreSQL development service
docs/
  COMPLETE_IMPLEMENTATION_GUIDE.md  Full step-by-step deployment guide
  ARCHITECTURE.md                   Architecture specification
  DEVELOPMENT_PROCESS.md            VM testing and verification
gap_analysis.md                     Feature completion audit
```

## Prerequisites

- Go 1.23 or newer
- .NET 8 SDK
- Node.js 20 or newer and npm
- Protocol Buffers compiler (`protoc`)
- PostgreSQL on the Master PC or another reachable host
- PostgreSQL command-line tools (`psql`, `createdb`, `pg_dump`, and `pg_restore`)

Docker is optional. The project can use a locally installed PostgreSQL server;
the Docker Compose database remains available for isolated development tests.

## Connect to PostgreSQL

The simplest setup uses PostgreSQL installed on the Master PC, with its normal
port `5432`; Docker is not required.

1. Start the PostgreSQL Windows service. Open **Services** from the Start menu,
   find the service named `postgresql-x64-<version>`, and make sure its status
   is **Running**.
2. Open **pgAdmin** and connect to your local PostgreSQL server. Use the
   `postgres` username and the password you chose when installing PostgreSQL.
   The server address is `localhost` and the default port is `5432`.
3. In pgAdmin, right-click **Databases** > **Create** > **Database**. Enter
   `Lab_management_system` as the database name and choose `postgres` as the
   owner, then save. Leave the database empty; the app adds its tables and
   initial admin account on first startup.
4. From the repository root, start the app:

   ```powershell
   Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
   .\scripts\start-development.ps1
   ```

5. At the prompts, press Enter to use `localhost`, port `5432`, database
   `Lab_management_system`, user `postgres`, and SSL mode `disable`. Enter the
   PostgreSQL installation password when prompted; password input is hidden.

The script tests the connection and applies the initial schema automatically.
When it reports that it is starting the backend and dashboard, open
`http://localhost:5173`. If PostgreSQL uses a different port or account, enter
those values at the prompts instead. The connection URL is not written to a
project file; it remains in the current PowerShell session until that window
is closed.

**Connection refused?** Confirm the PostgreSQL service is running and that
pgAdmin connects to the same host and port. **Password authentication failed?**
Use the password for the PostgreSQL database user, not the Lab Management
admin password. If the error says `fe_sendauth: no password supplied`, rerun
the script and type the PostgreSQL password at the hidden password prompt; do
not press Enter at that prompt. If the script does not prompt again, first run
`Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue` in that terminal.
If this is a remote PostgreSQL server, use its hostname, port, database
account, and the SSL mode required by that server.

For unattended or repeat startup, you can set `DATABASE_URL` in the current
PowerShell session before running the script. URL-encode special characters
in the password:

```powershell
$env:DATABASE_URL = 'postgres://postgres:URL_ENCODED_PASSWORD@localhost:5432/Lab_management_system?sslmode=disable'
.\scripts\start-development.ps1
```

Do not commit a real password to `.env.example` or other project files.

## Generate the gRPC clients

If `protoc` is reported as not recognized after installation, close and reopen
the VS Code window so it receives the updated Windows PATH. In an existing
PowerShell terminal, refresh PATH without restarting Windows:

```powershell
$env:Path = [Environment]::GetEnvironmentVariable('Path','Machine') + ';' +
  [Environment]::GetEnvironmentVariable('Path','User')
protoc --version
```

The repository script also resolves the WinGet installation path directly:

```powershell
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

.\scripts\generate-proto.ps1
```

## Run the services

For the normal development workflow, start PostgreSQL and create the empty
`Lab_management_system` database as described above, then run one command from
the repository root. It connects, applies the schema if the database is
empty, and opens the Go backend and Vite dashboard in separate PowerShell
windows. If `DATABASE_URL` is unset, it prompts for connection details and
hides password input:

```powershell
Set-Location 'D:\ayush projects\Lab_management_system'
Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
.\scripts\start-development.ps1
```

Use `-ResetDatabase` only when you intentionally want to remove all student,
session, activity, tool, and command data:

```powershell
.\scripts\start-development.ps1 -ResetDatabase
```

To run the backend manually, enter the database connection details securely
before starting Go:

```powershell
. .\scripts\postgresql.ps1
$env:DATABASE_URL = Read-LabDatabaseUrl
Set-Location backend-go
go run .\cmd\master
```

Terminal 2:

```powershell
Set-Location admin-vite
npm install
npm run dev
```

Open `http://localhost:5173` and sign in with:

```text
Admin ID: admin
Admin password: the password chosen in the startup prompt
```

For a new database, startup asks you to set and confirm a Master password of at
least 12 characters. If an older database still has the known development
password, startup requires replacing it before launching the services. The
password is not stored in the repository. In the dashboard, configure the
authenticator before provisioning student PCs; it is the online recovery
method if the shared Master password is forgotten.

Use the authenticated student-provisioning form to choose each student's ID,
name, and password. Student credentials are stored as PostgreSQL password
hashes and work on every connected workstation. The dashboard refreshes the
student list, workstation details, and event history every three seconds; a
workstation must have a recent heartbeat before a student can sign in.

To remove all existing student profiles and restore the development database
to its default tool catalogue, run:

```powershell
.\scripts\start-development.ps1 -ResetDatabase
```

This clears student accounts and workstation activity while preserving the
existing Master login. On a new database, startup asks you to create the
Master password before applying the initial migration. Workstations are
created dynamically when a real LabAgent connects and sends its first
heartbeat.

## Move the database to another Master PC

Changing the connection details only selects a different database; it does not
copy records. To move records, create a custom-format backup on the source
Master, securely transfer the file, and restore it into an empty database on
the destination Master:

```powershell
.\scripts\backup-database.ps1 -OutputPath 'D:\secure-backups\lab-management.dump'
# On the destination, create an empty database first, then run:
.\scripts\restore-database.ps1 -BackupPath 'D:\secure-backups\lab-management.dump'
```

Both scripts prompt for connection details if `DATABASE_URL` is unset. Restore
refuses to proceed if the target database contains user objects; it will not
overwrite existing records. Backups contain student and administrator data,
including password hashes, so store and transfer them as confidential files.
If a restore fails partway through, discard and recreate the target database
before trying again.

### Change the Master PC

1. On the current Master, back up PostgreSQL using the command above and
   securely transfer the backup to the new Master.
2. Install the project prerequisites on the new Master, start its PostgreSQL
   service, create an empty `Lab_management_system` database, and restore the
   backup into it. Start the project with the new Master’s database
   credentials; changing `DATABASE_URL` alone does not move records.
3. Configure secure mode on the new Master with a server certificate for its
   reachable private-network or VPN address. Do not expose PostgreSQL or the
   admin HTTP port to the public Internet.
4. In the authenticated dashboard, download a fresh bundle for each
   workstation’s exact Windows hostname. Copy each ZIP to its workstation,
   extract it, and run `Install-LabAgent.cmd` as Administrator on a supported
   Windows 11 Education or Enterprise device. The installer stops the old
   client and service, replaces the workstation certificate, and configures
   LabClient as the Shell Launcher kiosk. The device restarts to apply the
   kiosk configuration. No Windows reinstall or **Full Revert** is needed.
5. Confirm each workstation is online and student records are present before
   shutting down the old Master.

The simplest migration is to create a new CA on the new Master and re-provision
every workstation with a fresh bundle. This preserves the restored student
records, but the old client certificates will no longer be trusted. Keep the
old Master available until all workstations have reconnected. Use the same
browser download-folder setup on the new Master if you want ZIPs saved in its
repository-root `student pc bundles` folder.

Terminal 3, on a Windows 11 client VM:

```powershell
dotnet run --project client-dotnet\LabClient
```

## Secure mode: first setup and normal startup

Secure mode uses mutual TLS (mTLS). The Master has a private CA key and a
server certificate; each student workstation gets its own client certificate
and private key, signed by that CA. This authenticates both ends of the gRPC
connection. HTTPS also protects the admin API and the ZIP download, which
contains the workstation private key. The CA private key stays on the Master
and is never included in a student bundle.

Secure mode applies to each Master process start, so use the secure-start
command every time you start the Master for lab use. The helper does not
install the development stack as a Windows service or start it automatically
at boot. The CA setup is persistent: the first run creates a CA if one is not
already in `certs\` and trusts it for the current Windows user; later runs
reuse that CA and refresh the server certificate without invalidating student
client certificates.

1. Start PostgreSQL and make sure the empty or existing
   `Lab_management_system` database is reachable.
2. To accept workstation connections on a private LAN, open PowerShell as
   Administrator and run the firewall helper from the repository root:

   ```powershell
   .\scripts\configure-master-network.ps1
   ```

   It allows gRPC port `8443` from the local subnet. For VPN use, scope the
   firewall rule to the VPN subnet instead; do not open database port `5432`
   or admin API port `8080` to the Internet.
3. Stop any previous backend/dashboard windows, open PowerShell in the
   repository root, and run:

   ```powershell
   .\scripts\start-secure.ps1
   ```

4. On the first run, if `DATABASE_URL` is unset, enter the PostgreSQL
   connection details at the prompts. The script detects the Master's active
   IPv4 address, creates the CA in `certs\` if needed (otherwise reuses it),
   issues the server certificate, publishes the self-contained workstation
   apps, and trusts the CA in the current Windows user's certificate store so
   the browser can connect to the HTTPS API.
5. Open `http://localhost:5173`, sign in, and configure **Master Credentials
   & Recovery**. Add the generated secret to an authenticator app and verify a
   current six-digit code. Change the shared Master password if needed; the
   same Master ID/password is used for online teacher exit from every student
   PC. Set up recovery before provisioning students.
6. Use **Register New Workstation** with each student's exact Windows hostname.
   Set the browser's default download
   location to the repository-root `student pc bundles` folder. This browser
   setting is done once per browser profile; the website cannot choose a
   local download path.
7. On each Windows 11 Education or Enterprise student PC, sign in with an
   existing local Windows Administrator account and keep it available for
   recovery. Copy and extract that PC's ZIP, then run `Install-LabAgent.cmd`
   and approve the Administrator prompt. The installer configures the dedicated
   kiosk account and restarts the PC; LabClient then accepts student
   credentials managed by the Master. Teacher exit requires online Master
   authorization. Repeat only when provisioning another PC, changing Master,
   or rotating the CA.

For later Master starts, stop the previous backend and dashboard windows, then
run `.\scripts\start-secure.ps1` again. It reuses the saved CA and
automatically refreshes the server certificate for the selected address.
If the Master has a stable DNS name reachable through a VPN, use that name
instead of the auto-detected local IP:

```powershell
.\scripts\start-secure.ps1 -MasterHttpUrl 'https://labmaster.example.internal:8080'
```

Make sure the VPN clients resolve that DNS name to the Master and the server
certificate includes it. A changed IP does not invalidate the client
certificates, but installed clients still have the old Master address; if
using an IP address that changes, re-download and run the installer on each
workstation. A stable DNS name avoids that address update. Do not expose
PostgreSQL or admin port `8080` to the public Internet; allow student
workstations to reach gRPC port `8443` only over the private network or VPN.
The ordinary `start-development.ps1` command remains insecure and is for
local development only.

For a disposable test only, run `setup-lab-agent.ps1 -TestMode` from an
elevated PowerShell window. This starts the agent and client without installing
a service; the copied test files remain under `C:\ProgramData\LabManagement`.
Use **Full Revert** from the authenticated Master dashboard to remove an
online workstation installation. It clears the Shell Launcher policy, disables
the kiosk account, removes the client/service/certificate, and restarts the PC
to normal Windows sign-in; student records on the Master are preserved.

## Validation

```powershell
Set-Location backend-go
go test ./...

Set-Location ..\admin-vite
npm test
npm run build

Set-Location ..
dotnet build client-dotnet\LabClient\LabClient.csproj
```

The complete VM, authentication, telemetry, admin command, and installation
verification procedure is in [docs/DEVELOPMENT_PROCESS.md](docs/DEVELOPMENT_PROCESS.md).
