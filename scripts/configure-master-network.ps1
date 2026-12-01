[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"
$principal = New-Object Security.Principal.WindowsPrincipal(
    [Security.Principal.WindowsIdentity]::GetCurrent()
)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "Run this script from an elevated PowerShell window (Run as Administrator)."
}

$ruleName = "Lab Management gRPC 8443"
Get-NetFirewallRule -DisplayName $ruleName -ErrorAction SilentlyContinue |
    Remove-NetFirewallRule

New-NetFirewallRule `
    -DisplayName $ruleName `
    -Direction Inbound `
    -Protocol TCP `
    -LocalPort 8443 `
    -Action Allow `
    -Profile Private `
    -RemoteAddress LocalSubnet `
    -Description "Allow private-subnet lab PCs to connect to the Master PC gRPC service."

Write-Host "Firewall rule created for TCP 8443 from the local subnet on the Private profile."
Write-Host "Use the Master PC IPv4 address shown by ipconfig on the same network as the laptop."
