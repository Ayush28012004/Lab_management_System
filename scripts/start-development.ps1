[CmdletBinding()]
param(
    [switch]$ResetDatabase,
    [switch]$Secure,
    [string]$MasterHttpUrl = $env:VITE_MASTER_HTTP_URL,
    [string]$CertificateDirectory
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
. (Join-Path $PSScriptRoot "postgresql.ps1")

function Set-PrivateDirectoryAcl {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$Purpose
    )

    $icacls = Join-Path $env:SystemRoot "System32\icacls.exe"
    $currentUserSid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    & $icacls $Path /inheritance:r /grant:r `
        "*$($currentUserSid):(OI)(CI)F" `
        "*S-1-5-18:(OI)(CI)F" `
        "*S-1-5-32-544:(OI)(CI)F" | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Unable to protect the $Purpose directory."
    }

    $directGrants = @(
        "*$($currentUserSid):F",
        "*S-1-5-18:F",
        "*S-1-5-32-544:F"
    )
    foreach ($entry in (Get-ChildItem -LiteralPath $Path -Force -ErrorAction Stop)) {
        & $icacls $entry.FullName /inheritance:r /grant:r @directGrants /T /C | Out-Null
        if ($LASTEXITCODE -ne 0) {
            throw "Unable to protect $($entry.FullName) in the $Purpose directory."
        }
    }
}

function Read-ConfirmedMasterPassword {
    $passwordSecure = Read-Host "Set the Master password (at least 12 characters)" -AsSecureString
    $confirmationSecure = Read-Host "Confirm the Master password" -AsSecureString
    $passwordPointer = [IntPtr]::Zero
    $confirmationPointer = [IntPtr]::Zero
    try {
        $passwordPointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($passwordSecure)
        $confirmationPointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($confirmationSecure)
        $password = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($passwordPointer)
        $confirmation = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($confirmationPointer)
    } finally {
        if ($passwordPointer -ne [IntPtr]::Zero) {
            [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($passwordPointer)
        }
        if ($confirmationPointer -ne [IntPtr]::Zero) {
            [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($confirmationPointer)
        }
        $passwordSecure.Dispose()
        $confirmationSecure.Dispose()
    }

    if ($password.Length -lt 12) {
        throw "The Master password must be at least 12 characters."
    }
    if ($password -cne $confirmation) {
        throw "The Master passwords did not match."
    }
    return $password
}

foreach ($port in @(5173, 8080, 8443)) {
    $listener = Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if ($listener) {
        $process = Get-Process -Id $listener.OwningProcess -ErrorAction SilentlyContinue
        $processName = if ($process) { $process.ProcessName } else { "unknown process" }
        throw "Port $port is already in use by PID $($listener.OwningProcess) ($processName). Stop the existing Master/dashboard windows before restarting."
    }
}

$databaseUrl = $env:DATABASE_URL
if ([string]::IsNullOrWhiteSpace($databaseUrl)) {
    $databaseUrl = Read-LabDatabaseUrl
}
$databaseConnection = ConvertFrom-LabDatabaseUrl -DatabaseUrl $databaseUrl
if ([string]::IsNullOrEmpty($databaseConnection.Password)) {
    Write-Host "DATABASE_URL has no password. Enter the PostgreSQL connection details again."
    $databaseUrl = Read-LabDatabaseUrl
    $databaseConnection = ConvertFrom-LabDatabaseUrl -DatabaseUrl $databaseUrl
}
$psql = Find-LabPostgresTool -Name "psql"

Write-Host "Connecting to PostgreSQL at $($databaseConnection.Host):$($databaseConnection.Port)/$($databaseConnection.Database)."
$null = Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
    -Arguments @("-At", "-c", "SELECT 1;")

$applicationTableCount = Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
    -Arguments @("-At", "-v", "ON_ERROR_STOP=1", "-c", "SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tablename IN ('users', 'workstations', 'tools', 'workstation_tools', 'sessions', 'activity_events', 'workstation_commands');")
switch ($applicationTableCount.Trim()) {
    "0" {
        Write-Host "A new database needs a Master password before setup."
        $masterPassword = Read-ConfirmedMasterPassword
        try {
            $env:LAB_MASTER_ADMIN_PASSWORD = $masterPassword
            Write-Host "Applying database schema..."
            Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
                -Arguments @("-v", "ON_ERROR_STOP=1", "-f", (Join-Path $root "backend-go\migrations\001_initial.sql"))
        } finally {
            Remove-Item Env:LAB_MASTER_ADMIN_PASSWORD -ErrorAction SilentlyContinue
            $masterPassword = $null
        }
    }
    "7" {
        Write-Host "Existing database schema detected."
    }
    default {
        throw "Found a partial application schema ($applicationTableCount of 7 tables); refusing to rerun the initial migration because it modifies existing records."
    }
}
$defaultMasterPasswordCount = Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
    -Arguments @("-At", "-v", "ON_ERROR_STOP=1", "-c", "SELECT count(*) FROM users WHERE role = 'admin' AND student_id = 'admin' AND password_hash = crypt('ayush28', password_hash);")
if ([int]$defaultMasterPasswordCount.Trim() -gt 0) {
    Write-Host "The known development Master password is still active; replace it before starting the Master."
    $masterPassword = Read-ConfirmedMasterPassword
    $credentialSqlFile = Join-Path $env:TEMP ("lab-master-credential-reset-" + [guid]::NewGuid().ToString("N") + ".sql")
    $credentialSql = @'
\getenv master_admin_password LAB_MASTER_ADMIN_PASSWORD
BEGIN;
UPDATE users
SET password_hash = crypt(:'master_admin_password', gen_salt('bf')), updated_at = now()
WHERE role = 'admin' AND student_id = 'admin'
  AND password_hash = crypt('ayush28', password_hash);
UPDATE sessions
SET active = false, logout_at = now()
WHERE active = true AND user_id IN (
    SELECT id FROM users WHERE role = 'admin' AND student_id = 'admin'
);
COMMIT;
'@
    try {
        Set-Content -LiteralPath $credentialSqlFile -Value $credentialSql -Encoding ASCII
        $env:LAB_MASTER_ADMIN_PASSWORD = $masterPassword
        Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
            -Arguments @("-v", "ON_ERROR_STOP=1", "-f", $credentialSqlFile)
    } finally {
        Remove-Item Env:LAB_MASTER_ADMIN_PASSWORD -ErrorAction SilentlyContinue
        Remove-Item -LiteralPath $credentialSqlFile -Force -ErrorAction SilentlyContinue
        $masterPassword = $null
    }
    $defaultMasterPasswordCount = Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
        -Arguments @("-At", "-v", "ON_ERROR_STOP=1", "-c", "SELECT count(*) FROM users WHERE role = 'admin' AND student_id = 'admin' AND password_hash = crypt('ayush28', password_hash);")
    if ([int]$defaultMasterPasswordCount.Trim() -ne 0) {
        throw "The default Master password is still active; refusing to start."
    }
}
Write-Host "Applying idempotent kiosk security migration..."
Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
    -Arguments @("-v", "ON_ERROR_STOP=1", "-f", (Join-Path $root "backend-go\migrations\002_kiosk_security.sql"))

if ($ResetDatabase) {
    Write-Host "Clearing student, workstation, session, event, command, and tool data..."
    $resetSql = @"
BEGIN;
TRUNCATE TABLE workstation_tools, activity_events, workstation_commands, sessions, workstations, tools RESTART IDENTITY;
DELETE FROM users WHERE role = 'student';
INSERT INTO tools (display_name, launch_command, install_command, activated) VALUES
('Visual Studio Code', 'code', 'Microsoft.VisualStudioCode', true),
('Windows Terminal', 'powershell.exe', 'Microsoft.WindowsTerminal', true),
('Text Editor (Notepad)', 'notepad.exe', 'notepad.exe', true),
('Temp Files Space', 'explorer.exe', 'explorer.exe', true);
COMMIT;
"@
    Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
        -Arguments @("-v", "ON_ERROR_STOP=1", "-c", $resetSql)
    $remainingRows = Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
        -Arguments @("-At", "-v", "ON_ERROR_STOP=1", "-c", "SELECT (SELECT count(*) FROM users WHERE role = 'student') + (SELECT count(*) FROM workstations) + (SELECT count(*) FROM sessions) + (SELECT count(*) FROM activity_events) + (SELECT count(*) FROM workstation_commands) + (SELECT count(*) FROM workstation_tools);")
    if ($remainingRows.Trim() -ne "0") {
        throw "Database reset finished with student or workstation records still present."
    }
    Write-Host "Student and workstation data cleared; administrator credentials preserved."
} else {
    Write-Host "Preserving existing database data."
}

$env:DATABASE_URL = $databaseUrl

$tlsCommand = ""
if ($Secure) {
    if ([string]::IsNullOrWhiteSpace($MasterHttpUrl)) {
        $defaultRoute = Get-NetRoute -AddressFamily IPv4 -DestinationPrefix "0.0.0.0/0" -ErrorAction SilentlyContinue |
            Sort-Object RouteMetric, InterfaceMetric |
            Select-Object -First 1
        $masterAddress = $null
        if ($defaultRoute) {
            $masterAddress = Get-NetIPAddress -InterfaceIndex $defaultRoute.InterfaceIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue |
                Where-Object { $_.AddressState -eq "Preferred" -and $_.IPAddress -notmatch '^(127|169\.254)\.' } |
                Select-Object -First 1
        }
        if (-not $masterAddress) {
            $masterAddress = Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue |
                Where-Object { $_.AddressState -eq "Preferred" -and $_.IPAddress -notmatch '^(127|169\.254)\.' } |
                Select-Object -First 1
        }
        if (-not $masterAddress) {
            throw "Could not detect a usable Master IPv4 address. Rerun with -MasterHttpUrl 'https://<reachable-master-name-or-ip>:8080'."
        }
        $MasterHttpUrl = "https://$($masterAddress.IPAddress):8080"
        Write-Host "Using detected Master address: $MasterHttpUrl"
    }
    try {
        $masterHttpUri = [Uri]$MasterHttpUrl
    } catch {
        throw "VITE_MASTER_HTTP_URL must be a valid HTTPS URL on port 8080."
    }
    if ($masterHttpUri.Scheme -ne "https" -or $masterHttpUri.Port -ne 8080 -or
        [string]::IsNullOrWhiteSpace($masterHttpUri.DnsSafeHost) -or
        $masterHttpUri.UserInfo -or $masterHttpUri.Query -or $masterHttpUri.Fragment -or
        ($masterHttpUri.AbsolutePath -ne "" -and $masterHttpUri.AbsolutePath -ne "/")) {
        throw "VITE_MASTER_HTTP_URL must be a valid HTTPS URL on port 8080."
    }
    if ($masterHttpUri.IsLoopback) {
        throw "Use a reachable Master IP address or DNS name, not localhost or a loopback address."
    }

    $parsedMasterIP = $null
    if ([System.Net.IPAddress]::TryParse($masterHttpUri.DnsSafeHost, [ref]$parsedMasterIP)) {
        $serverName = $env:COMPUTERNAME
        $serverIP = $parsedMasterIP.ToString()
    } else {
        $serverName = $masterHttpUri.DnsSafeHost
        $serverIP = ""
    }
    $masterGrpcUriBuilder = New-Object System.UriBuilder($masterHttpUri)
    $masterGrpcUriBuilder.Port = 8443
    $masterGrpcUriBuilder.Path = ""
    $masterGrpcUriBuilder.Query = ""
    $masterGrpcUriBuilder.Fragment = ""
    $masterGrpcAddress = $masterGrpcUriBuilder.Uri.GetLeftPart([System.UriPartial]::Authority)

    & (Join-Path $PSScriptRoot "publish-workstation.ps1")

    if ([string]::IsNullOrWhiteSpace($CertificateDirectory)) {
        $CertificateDirectory = Join-Path $root "certs"
    } else {
        $CertificateDirectory = [IO.Path]::GetFullPath($CertificateDirectory)
    }
    New-Item -ItemType Directory -Force -Path $CertificateDirectory | Out-Null
    Set-PrivateDirectoryAcl -Path $CertificateDirectory -Purpose "Master certificate"
    $masterTotpKeyPath = Join-Path $CertificateDirectory "master-totp.key"
    if (-not (Test-Path -LiteralPath $masterTotpKeyPath -PathType Leaf)) {
        $totpAlreadyEnrolled = Invoke-LabPostgresTool -ToolPath $psql -Connection $databaseConnection `
            -Arguments @("-At", "-c", "SELECT totp_enabled FROM master_security_settings WHERE singleton = true;")
        if ($totpAlreadyEnrolled.Trim() -eq "t") {
            throw "The Master TOTP encryption key is missing while an authenticator is enrolled. Restore certs\master-totp.key from the Master backup before starting."
        }
        $masterTotpKey = New-Object byte[] 32
        $random = [System.Security.Cryptography.RandomNumberGenerator]::Create()
        try {
            $random.GetBytes($masterTotpKey)
            [System.IO.File]::WriteAllBytes($masterTotpKeyPath, $masterTotpKey)
        } finally {
            [Array]::Clear($masterTotpKey, 0, $masterTotpKey.Length)
            $random.Dispose()
        }
    }
    Set-PrivateDirectoryAcl -Path $CertificateDirectory -Purpose "Master certificate"
    $caCertificatePath = Join-Path $CertificateDirectory "ca.crt"
    $caPrivateKeyPath = Join-Path $CertificateDirectory "ca.key"
    $hasCaCertificate = Test-Path -LiteralPath $caCertificatePath -PathType Leaf
    $hasCaPrivateKey = Test-Path -LiteralPath $caPrivateKeyPath -PathType Leaf
    if ($hasCaCertificate -ne $hasCaPrivateKey) {
        throw "The certificate directory contains only one CA file. Restore both ca.crt and ca.key or choose a new certificate directory; the script will not replace a partial CA."
    }
    $certgenArguments = @(
        "run", ".\cmd\certgen",
        "--out", $CertificateDirectory,
        "--server-name", $serverName,
        "--server-ip", $serverIP,
        "--client-name", "WORKSTATION-BOOTSTRAP"
    )
    if ($hasCaCertificate) {
        $certgenArguments += "--reuse-ca"
        Write-Host "Reusing the existing CA and refreshing the Master server certificate."
    } else {
        Write-Host "Creating a new Master CA and server certificate."
    }
    Push-Location (Join-Path $root "backend-go")
    try {
        & go @certgenArguments
        if ($LASTEXITCODE -ne 0) {
            throw "Certificate generation failed with exit code $LASTEXITCODE."
        }
    } finally {
        Pop-Location
    }
    Set-PrivateDirectoryAcl -Path $CertificateDirectory -Purpose "Master certificate"

    $agentPath = Join-Path $root "client-dotnet\publish\LabAgent\LabAgent.exe"
    $clientPath = Join-Path $root "client-dotnet\publish\LabClient\LabClient.exe"
    $bundleDirectory = Join-Path $root "student pc bundles"
    $requiredFiles = @(
        (Join-Path $CertificateDirectory "server.crt"),
        (Join-Path $CertificateDirectory "server.key"),
        (Join-Path $CertificateDirectory "ca.crt"),
        (Join-Path $CertificateDirectory "ca.key"),
        (Join-Path $CertificateDirectory "ca.der"),
        $agentPath,
        $clientPath
    )
    foreach ($path in $requiredFiles) {
        if (-not (Test-Path -LiteralPath $path -PathType Leaf)) {
            throw "Required secure provisioning file was not found: $path"
        }
    }
    New-Item -ItemType Directory -Force -Path $bundleDirectory | Out-Null
    Set-PrivateDirectoryAcl -Path $bundleDirectory -Purpose "student pc bundles"

    $caCertificate = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2((Join-Path $CertificateDirectory "ca.der"))
    $trustedRootStore = New-Object System.Security.Cryptography.X509Certificates.X509Store("Root", "CurrentUser")
    $rootStoreOpened = $false
    try {
        $trustedRootStore.Open([System.Security.Cryptography.X509Certificates.OpenFlags]::ReadWrite)
        $rootStoreOpened = $true
        $trustedCA = $trustedRootStore.Certificates.Find(
            [System.Security.Cryptography.X509Certificates.X509FindType]::FindByThumbprint,
            $caCertificate.Thumbprint,
            $false
        )
        if ($trustedCA.Count -eq 0) {
            $trustedRootStore.Add($caCertificate)
            Write-Host "Trusted the Lab Management CA for the current Windows user (one-time browser setup)."
        } else {
            Write-Host "The Lab Management CA is already trusted for the current Windows user."
        }
    } finally {
        if ($rootStoreOpened) {
            $trustedRootStore.Close()
        }
        $caCertificate.Dispose()
    }

    $tlsCommand = @"
`$env:TLS_CERT_FILE = '$CertificateDirectory\server.crt'
`$env:TLS_KEY_FILE = '$CertificateDirectory\server.key'
`$env:TLS_CLIENT_CA_FILE = '$CertificateDirectory\ca.crt'
`$env:TLS_CLIENT_CA_KEY_FILE = '$CertificateDirectory\ca.key'
`$env:MASTER_TOTP_KEY_FILE = '$masterTotpKeyPath'
`$env:LAB_AGENT_EXECUTABLE = '$agentPath'
`$env:LAB_CLIENT_EXECUTABLE = '$clientPath'
`$env:MASTER_GRPC_ADDRESS = '$masterGrpcAddress'
"@
}
$backendCommand = @"
`$env:GRPC_LISTEN_ADDRESS = '0.0.0.0:8443'
`$env:HTTP_LISTEN_ADDRESS = '0.0.0.0:8080'
$tlsCommand
Set-Location '$root\backend-go'
go run .\cmd\master
"@
$adminCommand = @"
`$env:VITE_MASTER_HTTP_URL = '$MasterHttpUrl'
Set-Location '$root\admin-vite'
npm run dev -- --host 127.0.0.1
"@
if (-not $Secure) {
    $adminCommand = @"
Set-Location '$root\admin-vite'
npm run dev -- --host 127.0.0.1
"@
}

Write-Host "Starting Go backend and admin dashboard..."
Start-Process powershell.exe -ArgumentList @("-NoExit", "-Command", $backendCommand)
Start-Process powershell.exe -ArgumentList @("-NoExit", "-Command", $adminCommand)

Write-Host ""
Write-Host "Admin dashboard: http://localhost:5173"
if ($Secure) {
    Write-Host "Admin API:       $MasterHttpUrl"
    Write-Host "gRPC:            https://<Master host>:8443"
    Write-Host "Bundle folder:   $bundleDirectory"
} else {
    Write-Host "Admin API:       http://localhost:8080"
    Write-Host "gRPC:            http://localhost:8443"
}
Write-Host "Admin login:     use the administrator credentials for this database."
