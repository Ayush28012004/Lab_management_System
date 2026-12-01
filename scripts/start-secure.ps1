[CmdletBinding()]
param(
    [switch]$ResetDatabase,
    [string]$MasterHttpUrl = $env:VITE_MASTER_HTTP_URL,
    [string]$CertificateDirectory
)

$arguments = @{ Secure = $true }
if ($ResetDatabase) {
    $arguments.ResetDatabase = $true
}
if (-not [string]::IsNullOrWhiteSpace($MasterHttpUrl)) {
    $arguments.MasterHttpUrl = $MasterHttpUrl
}
if (-not [string]::IsNullOrWhiteSpace($CertificateDirectory)) {
    $arguments.CertificateDirectory = $CertificateDirectory
}

& (Join-Path $PSScriptRoot "start-development.ps1") @arguments
