function Find-LabPostgresTool {
    param([Parameter(Mandatory)][string]$Name)

    $command = Get-Command "$Name.exe" -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($command) {
        return $command.Source
    }

    $installRoot = Join-Path $env:ProgramFiles "PostgreSQL"
    if (Test-Path -LiteralPath $installRoot) {
        $installations = Get-ChildItem -LiteralPath $installRoot -Directory |
            Sort-Object { try { [version]$_.Name } catch { [version]"0.0" } } -Descending
        foreach ($installation in $installations) {
            $candidate = Join-Path $installation.FullName "bin\$Name.exe"
            if (Test-Path -LiteralPath $candidate -PathType Leaf) {
                return $candidate
            }
        }
    }

    throw "PostgreSQL utility '$Name.exe' was not found. Add PostgreSQL's bin directory to PATH or install the PostgreSQL command-line tools."
}

function Read-LabDatabaseUrl {
    $hostName = Read-Host "PostgreSQL host [localhost]"
    if ([string]::IsNullOrWhiteSpace($hostName)) {
        $hostName = "localhost"
    }

    $portText = Read-Host "PostgreSQL port [5432]"
    if ([string]::IsNullOrWhiteSpace($portText)) {
        $portText = "5432"
    }
    $port = 0
    if (-not [int]::TryParse($portText, [ref]$port) -or $port -lt 1 -or $port -gt 65535) {
        throw "PostgreSQL port must be a number between 1 and 65535."
    }

    $database = Read-Host "Database name [Lab_management_system]"
    if ([string]::IsNullOrWhiteSpace($database)) {
        $database = "Lab_management_system"
    }
    $username = Read-Host "PostgreSQL username [postgres]"
    if ([string]::IsNullOrWhiteSpace($username)) {
        $username = "postgres"
    }
    $securePassword = Read-Host "PostgreSQL password (input hidden; required)" -AsSecureString
    if ($securePassword.Length -eq 0) {
        throw "The PostgreSQL password was blank. Rerun the script and enter the password for the PostgreSQL user."
    }
    $passwordPointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($securePassword)
    try {
        $password = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($passwordPointer)
    } finally {
        [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($passwordPointer)
    }

    $sslMode = Read-Host "SSL mode [disable]"
    if ([string]::IsNullOrWhiteSpace($sslMode)) {
        $sslMode = "disable"
    }
    if ($sslMode -notin @("disable", "allow", "prefer", "require", "verify-ca", "verify-full")) {
        throw "Unsupported PostgreSQL SSL mode '$sslMode'."
    }

    $authorityHost = $hostName
    if ($hostName.Contains(":") -and -not $hostName.StartsWith("[")) {
        $authorityHost = "[$hostName]"
    }
    $userInfo = [Uri]::EscapeDataString($username)
    if (-not [string]::IsNullOrEmpty($password)) {
        $userInfo += ":" + [Uri]::EscapeDataString($password)
    }
    $databaseUrl = "postgres://$userInfo@$authorityHost`:$port/$([Uri]::EscapeDataString($database))?sslmode=$sslMode"
    $password = $null
    return $databaseUrl
}

function ConvertFrom-LabDatabaseUrl {
    param([Parameter(Mandatory)][string]$DatabaseUrl)

    try {
        $uri = [Uri]$DatabaseUrl
    } catch {
        throw "DATABASE_URL must be a valid PostgreSQL connection URI."
    }
    if ($uri.Scheme -notin @("postgres", "postgresql") -or
        [string]::IsNullOrWhiteSpace($uri.Host) -or
        [string]::IsNullOrWhiteSpace($uri.AbsolutePath.Trim("/"))) {
        throw "DATABASE_URL must include a PostgreSQL host and database name."
    }

    $userInfo = $uri.UserInfo
    $separator = $userInfo.IndexOf(":")
    if ($separator -lt 0) {
        $username = [Uri]::UnescapeDataString($userInfo)
        $password = ""
    } else {
        $username = [Uri]::UnescapeDataString($userInfo.Substring(0, $separator))
        $password = [Uri]::UnescapeDataString($userInfo.Substring($separator + 1))
    }
    if ([string]::IsNullOrWhiteSpace($username)) {
        throw "DATABASE_URL must include a PostgreSQL username."
    }

    $port = if ($uri.Port -lt 1) { 5432 } else { $uri.Port }
    $database = [Uri]::UnescapeDataString($uri.AbsolutePath.TrimStart("/"))
    $sslMode = "prefer"
    foreach ($pair in $uri.Query.TrimStart("?").Split("&")) {
        $parts = $pair -split "=", 2
        if ($parts.Count -eq 2 -and [Uri]::UnescapeDataString($parts[0]) -eq "sslmode") {
            $sslMode = [Uri]::UnescapeDataString($parts[1])
        }
    }

    return [PSCustomObject]@{
        Host = $uri.Host
        Port = $port
        Database = $database
        Username = $username
        Password = $password
        SslMode = $sslMode
    }
}

function Invoke-LabPostgresTool {
    param(
        [Parameter(Mandatory)][string]$ToolPath,
        [Parameter(Mandatory)][PSObject]$Connection,
        [Parameter(Mandatory)][string[]]$Arguments
    )

    $hadPassword = Test-Path Env:PGPASSWORD
    $oldPassword = $env:PGPASSWORD
    $hadSslMode = Test-Path Env:PGSSLMODE
    $oldSslMode = $env:PGSSLMODE
    try {
        $env:PGPASSWORD = $Connection.Password
        $env:PGSSLMODE = $Connection.SslMode
        & $ToolPath -w -h $Connection.Host -p "$($Connection.Port)" `
            -U $Connection.Username -d $Connection.Database @Arguments
        $exitCode = $LASTEXITCODE
    } finally {
        if ($hadPassword) {
            $env:PGPASSWORD = $oldPassword
        } else {
            Remove-Item Env:PGPASSWORD -ErrorAction SilentlyContinue
        }
        if ($hadSslMode) {
            $env:PGSSLMODE = $oldSslMode
        } else {
            Remove-Item Env:PGSSLMODE -ErrorAction SilentlyContinue
        }
    }

    if ($exitCode -ne 0) {
        throw "PostgreSQL utility '$ToolPath' failed with exit code $exitCode."
    }
}
