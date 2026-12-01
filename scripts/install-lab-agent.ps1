[CmdletBinding()]
param(
    [string]$PublishPath = "C:\LabAgent"
)

$ErrorActionPreference = "Stop"
$principal = New-Object Security.Principal.WindowsPrincipal(
    [Security.Principal.WindowsIdentity]::GetCurrent()
)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "Run this script from an elevated PowerShell window."
}

$serviceName = "LabManagementAgent"
$binary = Join-Path $PublishPath "LabAgent.exe"
if (-not (Test-Path $binary)) {
    throw "Published agent not found at $binary"
}

sc.exe stop $serviceName | Out-Null
sc.exe delete $serviceName | Out-Null
sc.exe create $serviceName binPath= "`"$binary`"" start= auto obj= LocalSystem | Out-Null
sc.exe description $serviceName "Maintains the authenticated Lab Management workstation connection." | Out-Null
sc.exe start $serviceName | Out-Null
Write-Host "Installed and started $serviceName."
