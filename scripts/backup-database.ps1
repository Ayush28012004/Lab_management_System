[CmdletBinding()]
param(
    [string]$OutputPath
)

$ErrorActionPreference = "Stop"
. (Join-Path $PSScriptRoot "postgresql.ps1")

$databaseUrl = $env:DATABASE_URL
if ([string]::IsNullOrWhiteSpace($databaseUrl)) {
    $databaseUrl = Read-LabDatabaseUrl
}
$connection = ConvertFrom-LabDatabaseUrl -DatabaseUrl $databaseUrl
$pgDump = Find-LabPostgresTool -Name "pg_dump"

if ([string]::IsNullOrWhiteSpace($OutputPath)) {
    $OutputPath = Join-Path (Get-Location) ("lab-management-{0}.dump" -f (Get-Date -Format "yyyyMMdd-HHmmss"))
}
$fullOutputPath = [IO.Path]::GetFullPath($OutputPath)
if (Test-Path -LiteralPath $fullOutputPath) {
    throw "Backup file already exists; choose a different path: $fullOutputPath"
}

$outputDirectory = Split-Path -Parent $fullOutputPath
if (-not (Test-Path -LiteralPath $outputDirectory -PathType Container)) {
    New-Item -ItemType Directory -Path $outputDirectory -Force | Out-Null
}

Write-Host "Creating a custom-format PostgreSQL backup at $fullOutputPath."
try {
    Invoke-LabPostgresTool -ToolPath $pgDump -Connection $connection -Arguments @(
        "--format=custom",
        "--no-owner",
        "--no-acl",
        "--file",
        $fullOutputPath
    )
} catch {
    if (Test-Path -LiteralPath $fullOutputPath -PathType Leaf) {
        Remove-Item -LiteralPath $fullOutputPath -Force
    }
    throw
}
if (-not (Test-Path -LiteralPath $fullOutputPath -PathType Leaf) -or
    (Get-Item -LiteralPath $fullOutputPath).Length -eq 0) {
    throw "PostgreSQL reported success but the backup file is missing or empty."
}

Write-Host "Backup completed. Treat this file as confidential; it contains the database records."
