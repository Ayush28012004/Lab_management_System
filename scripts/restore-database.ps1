[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$BackupPath
)

$ErrorActionPreference = "Stop"
. (Join-Path $PSScriptRoot "postgresql.ps1")

$fullBackupPath = [IO.Path]::GetFullPath($BackupPath)
if (-not (Test-Path -LiteralPath $fullBackupPath -PathType Leaf)) {
    throw "Backup file was not found: $fullBackupPath"
}

$databaseUrl = $env:DATABASE_URL
if ([string]::IsNullOrWhiteSpace($databaseUrl)) {
    $databaseUrl = Read-LabDatabaseUrl
}
$connection = ConvertFrom-LabDatabaseUrl -DatabaseUrl $databaseUrl
$psql = Find-LabPostgresTool -Name "psql"
$pgRestore = Find-LabPostgresTool -Name "pg_restore"

$objectCount = Invoke-LabPostgresTool -ToolPath $psql -Connection $connection -Arguments @(
    "-At",
    "-v", "ON_ERROR_STOP=1",
    "-c", "SELECT (SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg_toast%') + (SELECT count(*) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg_toast%') + (SELECT count(*) FROM pg_namespace WHERE nspname NOT IN ('pg_catalog', 'information_schema', 'public') AND nspname NOT LIKE 'pg_%');"
)
if ($objectCount.Trim() -ne "0") {
    throw "Restore refused: the target database contains $($objectCount.Trim()) user objects. Create and select a separate empty database; existing data will not be overwritten."
}

Write-Host "Restoring $fullBackupPath into the empty database $($connection.Database)."
Invoke-LabPostgresTool -ToolPath $pgRestore -Connection $connection -Arguments @(
    "--no-owner",
    "--no-acl",
    "--exit-on-error",
    $fullBackupPath
)
Write-Host "Restore completed. The database is ready for the application."
