package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type provisionWorkstationRequest struct {
	AdminSessionID string `json:"admin_session_id"`
	Hostname       string `json:"hostname"`
}

func (s *Server) provisionWorkstation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request provisionWorkstationRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if err := s.requireAdmin(r.Context(), request.AdminSessionID); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	hostname := strings.TrimSpace(request.Hostname)
	if !validHostname(hostname) {
		http.Error(w, "invalid Windows hostname", http.StatusBadRequest)
		return
	}
	masterGrpcAddress, err := validateMasterGRPCAddress(os.Getenv("MASTER_GRPC_ADDRESS"))
	if err != nil {
		http.Error(w, "Workstation bundles require the Master to run in secure mode. Start it with .\\scripts\\start-secure.ps1; "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	if err := writeProvisioningBundle(w, hostname, masterGrpcAddress); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func validHostname(hostname string) bool {
	return len(hostname) <= 255 &&
		regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`).MatchString(hostname)
}

func validateMasterGRPCAddress(address string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" ||
		parsed.Port() != "8443" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", errors.New("MASTER_GRPC_ADDRESS must be an HTTPS URL on port 8443")
	}
	parsed.Path = ""
	parsed.RawPath = ""
	return parsed.String(), nil
}

func writeProvisioningBundle(w http.ResponseWriter, hostname, masterGrpcAddress string) error {
	caCertFile, caKeyFile := os.Getenv("TLS_CLIENT_CA_FILE"), os.Getenv("TLS_CLIENT_CA_KEY_FILE")
	agentPath, clientPath := os.Getenv("LAB_AGENT_EXECUTABLE"), os.Getenv("LAB_CLIENT_EXECUTABLE")
	if caCertFile == "" || caKeyFile == "" || agentPath == "" || clientPath == "" {
		return errors.New("TLS CA files, LAB_AGENT_EXECUTABLE, and LAB_CLIENT_EXECUTABLE are required")
	}
	caCertData, err := os.ReadFile(caCertFile)
	if err != nil {
		return fmt.Errorf("read CA certificate: %w", err)
	}
	caKeyData, err := os.ReadFile(caKeyFile)
	if err != nil {
		return fmt.Errorf("read CA private key: %w", err)
	}
	caBlock, _ := pem.Decode(caCertData)
	keyBlock, _ := pem.Decode(caKeyData)
	if caBlock == nil || keyBlock == nil {
		return errors.New("invalid CA PEM material")
	}
	ca, err := x509.ParseCertificate(caBlock.Bytes)
	if err != nil {
		return fmt.Errorf("parse CA certificate: %w", err)
	}
	key, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return fmt.Errorf("parse CA private key: %w", err)
	}
	caKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return errors.New("CA key is not RSA")
	}
	clientKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("generate client key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return fmt.Errorf("generate certificate serial: %w", err)
	}
	clientDER, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: hostname},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().AddDate(2, 0, 0),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}, ca, &clientKey.PublicKey, caKey)
	if err != nil {
		return fmt.Errorf("issue client certificate: %w", err)
	}
	clientKeyDER, err := x509.MarshalPKCS8PrivateKey(clientKey)
	if err != nil {
		return fmt.Errorf("encode client key: %w", err)
	}
	var bundle bytes.Buffer
	archive := zip.NewWriter(&bundle)
	files := map[string][]byte{
		"ca.crt":                       caCertData,
		hostname + ".crt":              pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: clientDER}),
		hostname + ".key":              pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: clientKeyDER}),
		"README-Install.txt":           []byte(provisioningReadme()),
		"setup-lab-agent.ps1":          []byte(provisioningScript(hostname, masterGrpcAddress)),
		"configure-shell-launcher.ps1": []byte(shellLauncherSystemScript()),
		"Install-LabAgent.cmd":         []byte(provisioningLauncher()),
	}
	for name, content := range files {
		entry, err := archive.Create(name)
		if err != nil {
			return err
		}
		if _, err := io.Copy(entry, bytes.NewReader(content)); err != nil {
			return err
		}
	}
	if err := addPublishedFiles(archive, agentPath, "LabAgent"); err != nil {
		return err
	}
	if err := addPublishedFiles(archive, clientPath, "LabClient"); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	bundleData := bundle.Bytes()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-lab-agent.zip"`, hostname))
	w.Header().Set("Content-Length", fmt.Sprint(len(bundleData)))
	_, err = w.Write(bundleData)
	return err
}

func addPublishedFiles(archive *zip.Writer, executablePath, folder string) error {
	publishDir := filepath.Dir(executablePath)
	return filepath.WalkDir(publishDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(publishDir, path)
		if err != nil {
			return err
		}
		writer, err := archive.Create(filepath.ToSlash(filepath.Join(folder, relative)))
		if err != nil {
			return err
		}
		_, err = writer.Write(content)
		return err
	})
}

func provisioningLauncher() string {
	return strings.ReplaceAll(`@echo off
setlocal
set "LAB_SETUP_SCRIPT=%~dp0setup-lab-agent.ps1"
if not exist "%LAB_SETUP_SCRIPT%" goto missingfiles
if not exist "%~dp0configure-shell-launcher.ps1" goto missingfiles
if not exist "%~dp0ca.crt" goto missingfiles
if not exist "%~dp0*.key" goto missingfiles
if not exist "%~dp0LabAgent\LabAgent.exe" goto missingfiles
if not exist "%~dp0LabClient\LabClient.exe" goto missingfiles
powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "$p = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent()); if ($p.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { exit 0 } else { exit 1 }" >nul 2>&1
if errorlevel 1 goto elevate
goto install

:elevate
set "LAB_INSTALL_CMD=%~f0"
powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "try { $child = Start-Process -FilePath $env:LAB_INSTALL_CMD -Verb RunAs -Wait -PassThru -ErrorAction Stop; exit $child.ExitCode } catch { exit 1 }"
if errorlevel 1 (
    echo Administrator approval was not granted or the elevated installer failed.
    goto failed
)
exit /b 0

:install
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%LAB_SETUP_SCRIPT%"
if errorlevel 1 goto failed
echo.
echo Installation completed. The PC must restart to enter the student kiosk.
echo Restarting now...
shutdown.exe /r /t 5
if errorlevel 1 goto failed
pause
exit /b 0

:missingfiles
echo The setup ZIP is incomplete. Extract the entire ZIP and run this file again.
goto failed

:failed
echo.
echo Installation failed. Review the error above.
pause
exit /b 1
`, "\n", "\r\n")
}

func provisioningReadme() string {
	return `LAB MANAGEMENT STUDENT PC SETUP

1. Use a Windows 11 Education or Enterprise PC and sign in with an existing
   Windows Administrator account. Keep that separate Administrator account
   available for recovery; this installer does not change its password.
2. Extract the entire ZIP and run Install-LabAgent.cmd. Approve the
   Administrator prompt. The installer checks the Windows edition and enables
   Shell Launcher, installs the bundled apps, and configures the kiosk shell.
3. After successful setup, the PC restarts automatically. It signs in to the
   dedicated kiosk account and opens LabClient. Students sign in there with
   credentials created by the Master.
4. Confirm the PC appears online in the Master dashboard.

For reinstalling or changing the Master, download and extract a fresh complete
ZIP. The installer stops the old service/client and replaces the old workstation
certificate and key; do not run a copied CMD or PowerShell file by itself.

This package is for the Windows hostname it was generated for. The Master
must be reachable over the configured private network or VPN.

The existing Windows Administrator account remains the local recovery path.
Teacher exit from the student shell requires online Master authorization.

Keep the ZIP private: it contains this workstation's client certificate key.
`
}

func shellLauncherSystemScript() string {
	return `param(
    [Parameter(Mandatory = $true)][string]$ConfigurationPath,
    [Parameter(Mandatory = $true)][string]$ResultPath
)
$ErrorActionPreference = "Stop"

try {
    $configuration = Get-Content -LiteralPath $ConfigurationPath -Raw -ErrorAction Stop
    [xml]$configurationDocument = $configuration
    if ($configurationDocument.DocumentElement.LocalName -ne "ShellLauncherConfiguration") {
        throw "The Shell Launcher configuration has an unexpected root element."
    }

    $namespace = "root\cimv2\mdm\dmmap"
    $instance = Get-CimInstance -Namespace $namespace -ClassName MDM_AssignedAccess -ErrorAction Stop
    if (-not $instance) {
        throw "Windows did not provide the MDM Assigned Access configuration instance."
    }
    $instance.ShellLauncher = [System.Net.WebUtility]::HtmlEncode($configuration)
    Set-CimInstance -CimInstance $instance -ErrorAction Stop | Out-Null

    $updatedInstance = Get-CimInstance -Namespace $namespace -ClassName MDM_AssignedAccess -ErrorAction Stop
    $appliedConfiguration = [System.Net.WebUtility]::HtmlDecode($updatedInstance.ShellLauncher)
    if ($appliedConfiguration -notlike "*LabClient.exe*" -or
        $appliedConfiguration -notlike "*AutoLogonAccount*") {
        throw "Windows did not retain the expected LabClient kiosk configuration."
    }

    Set-Content -LiteralPath $ResultPath -Value "OK" -Encoding ASCII -Force
} catch {
    Set-Content -LiteralPath $ResultPath -Value ("ERROR: " + $_.Exception.Message) -Encoding UTF8 -Force
    exit 1
}
`
}

func provisioningScript(hostname, masterGrpcAddress string) string {
	return fmt.Sprintf(`param([switch]$TestMode)
$ErrorActionPreference = "Stop"
$principal = New-Object Security.Principal.WindowsPrincipal(
    [Security.Principal.WindowsIdentity]::GetCurrent()
)
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "Run Install-LabAgent.cmd and approve the Administrator prompt."
}

$root = "C:\ProgramData\LabManagement"
$certs = Join-Path $root "certs"
$agentDirectory = Join-Path $root "LabAgent"
$clientDirectory = Join-Path $root "LabClient"
$shellLauncherScript = Join-Path $root "configure-shell-launcher.ps1"
$shellLauncherConfiguration = Join-Path $root "shell-launcher.xml"
$shellLauncherResult = Join-Path $root "shell-launcher-result.txt"
$agentPath = Join-Path $agentDirectory "LabAgent.exe"
$clientPath = Join-Path $clientDirectory "LabClient.exe"
$legacyAgentPath = Join-Path $root "LabAgent.exe"
$legacyClientPath = Join-Path $root "LabClient.exe"
$masterGrpcAddress = '%s'
$icacls = Join-Path $env:SystemRoot "System32\icacls.exe"
$takeown = Join-Path $env:SystemRoot "System32\takeown.exe"
$currentUserSid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
$operatingSystem = Get-CimInstance Win32_OperatingSystem -ErrorAction Stop
if ($operatingSystem.Caption -notmatch "Windows 11 (Education|Enterprise)") {
    throw "This kiosk installer requires Windows 11 Education or Enterprise. Detected: $($operatingSystem.Caption)"
}
if ($operatingSystem.OSArchitecture -notmatch "64") {
    throw "This bundle contains Windows x64 applications and requires 64-bit Windows."
}
if ([version]$operatingSystem.Version -lt [version]"10.0.22000") {
    throw "This kiosk installer requires Windows 11 (build 22000 or newer)."
}
$shellLauncherFeature = Get-WindowsOptionalFeature -Online -FeatureName "Client-EmbeddedShellLauncher" -ErrorAction Stop
if (-not $shellLauncherFeature) {
    throw "The Windows Shell Launcher feature is unavailable on this edition."
}
$localUserSidsBeforeSetup = @(
    Get-CimInstance Win32_UserAccount -Filter "LocalAccount=True" -ErrorAction Stop |
        ForEach-Object { $_.SID }
)
$installerRegistryPath = "HKLM:\SOFTWARE\LabManagement"
$previousKioskUserSid = (Get-ItemProperty -Path $installerRegistryPath -Name KioskUserSid -ErrorAction SilentlyContinue).KioskUserSid
if ($localUserSidsBeforeSetup -notcontains $currentUserSid) {
    throw "The signed-in Administrator account is not a local account. Use an existing local Windows Administrator account for installation and recovery."
}
$masterUri = [Uri]$masterGrpcAddress
if (-not (Test-NetConnection -ComputerName $masterUri.DnsSafeHost -Port $masterUri.Port -InformationLevel Quiet -WarningAction SilentlyContinue)) {
    throw "Cannot reach the Master gRPC port at $masterGrpcAddress. Confirm the Master is running securely and this PC has access to its network or VPN before installing."
}

function Set-WorkstationCertificatePermissions([string]$KioskUserSid) {
    $directGrants = @(
        "*$($currentUserSid):F",
        "*S-1-5-18:F",
        "*S-1-5-32-544:F"
    )
    $directoryGrants = @($directGrants)
    $fileGrants = @($directGrants)
    $inheritedGrants = @(
        "*$($currentUserSid):(OI)(CI)F",
        "*S-1-5-18:(OI)(CI)F",
        "*S-1-5-32-544:(OI)(CI)F"
    )
    if ($KioskUserSid) {
        $directoryGrants += "*$($KioskUserSid):RX"
        $fileGrants += "*$($KioskUserSid):R"
        $inheritedGrants += "*$($KioskUserSid):(OI)(CI)R"
    }
    & $icacls $certs /inheritance:r /grant:r $directoryGrants | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Unable to protect the workstation certificate directory."
    }

    & $icacls $certs /grant $inheritedGrants | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Unable to set secure inherited permissions on the workstation certificate directory."
    }

    foreach ($entry in (Get-ChildItem -LiteralPath $certs -Force -ErrorAction Stop)) {
        & $icacls $entry.FullName /inheritance:r /grant:r $fileGrants /T /C | Out-Null
        if ($LASTEXITCODE -ne 0) {
            throw "Unable to protect $($entry.FullName) in the workstation certificate directory."
        }
    }
}
New-Item -ItemType Directory -Force -Path @($root, $certs) | Out-Null
if (-not $TestMode) {
    $serviceName = "LabManagementAgent"
    $clientPaths = @($clientPath, $legacyClientPath)
    $clientProcesses = Get-CimInstance Win32_Process -Filter "Name = 'LabClient.exe'" |
        Where-Object { $_.ExecutablePath -in $clientPaths }
    foreach ($process in $clientProcesses) {
        Stop-Process -Id $process.ProcessId -Force -ErrorAction Stop
    }
    for ($attempt = 0; $attempt -lt 15; $attempt++) {
        $clientProcesses = Get-CimInstance Win32_Process -Filter "Name = 'LabClient.exe'" |
            Where-Object { $_.ExecutablePath -in $clientPaths }
        if (-not $clientProcesses) {
            break
        }
        Start-Sleep -Seconds 1
    }
    if ($clientProcesses) {
        throw "The previous LabClient process did not stop; no files were replaced."
    }

    $existingService = Get-Service -Name $serviceName -ErrorAction SilentlyContinue
    if ($existingService) {
        Stop-Service -Name $serviceName -Force -ErrorAction SilentlyContinue
        for ($attempt = 0; $attempt -lt 30; $attempt++) {
            $existingService = Get-Service -Name $serviceName -ErrorAction SilentlyContinue
            if (-not $existingService -or $existingService.Status -eq "Stopped") {
                break
            }
            Start-Sleep -Seconds 1
        }
        if ($existingService -and $existingService.Status -ne "Stopped") {
            throw "Unable to stop the existing $serviceName service; no files were replaced."
        }
        sc.exe delete $serviceName | Out-Null
        if ($LASTEXITCODE -ne 0) {
            throw "Unable to remove the existing $serviceName service."
        }
        for ($attempt = 0; $attempt -lt 15; $attempt++) {
            if (-not (Get-Service -Name $serviceName -ErrorAction SilentlyContinue)) {
                break
            }
            Start-Sleep -Seconds 1
        }
        if (Get-Service -Name $serviceName -ErrorAction SilentlyContinue) {
            throw "The existing $serviceName service is still being removed. Run the installer again shortly."
        }
    }

    $agentPaths = @($agentPath, $legacyAgentPath)
    $agentProcesses = Get-CimInstance Win32_Process -Filter "Name = 'LabAgent.exe'" |
        Where-Object { $_.ExecutablePath -in $agentPaths }
    foreach ($process in $agentProcesses) {
        Stop-Process -Id $process.ProcessId -Force -ErrorAction Stop
    }
    for ($attempt = 0; $attempt -lt 15; $attempt++) {
        $agentProcesses = Get-CimInstance Win32_Process -Filter "Name = 'LabAgent.exe'" |
            Where-Object { $_.ExecutablePath -in $agentPaths }
        if (-not $agentProcesses) {
            break
        }
        Start-Sleep -Seconds 1
    }
    if ($agentProcesses) {
        throw "The previous LabAgent process did not stop; no files were replaced."
    }

    & $takeown /F $certs /R /A /D Y | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Unable to take ownership of the existing workstation certificate files."
    }
    Set-WorkstationCertificatePermissions
    Get-ChildItem -LiteralPath $certs -File -ErrorAction SilentlyContinue |
        Where-Object { $_.Name -ne "ca.crt" -and $_.Extension -in @(".crt", ".key") } |
        Remove-Item -Force -ErrorAction Stop

    foreach ($directory in @($agentDirectory, $clientDirectory)) {
        if (Test-Path -LiteralPath $directory -PathType Container) {
            Remove-Item -LiteralPath $directory -Recurse -Force -ErrorAction Stop
        }
    }
    Get-ChildItem -LiteralPath $root -File -Force -ErrorAction Stop |
        Remove-Item -Force -ErrorAction Stop
}
New-Item -ItemType Directory -Force -Path @($agentDirectory, $clientDirectory) | Out-Null
Copy-Item "$PSScriptRoot\ca.crt" (Join-Path $certs "ca.crt") -Force
Copy-Item "$PSScriptRoot\%s.crt" (Join-Path $certs "%s.crt") -Force
Copy-Item "$PSScriptRoot\%s.key" (Join-Path $certs "%s.key") -Force
Copy-Item "$PSScriptRoot\LabAgent\*" $agentDirectory -Recurse -Force
Copy-Item "$PSScriptRoot\LabClient\*" $clientDirectory -Recurse -Force
Copy-Item "$PSScriptRoot\configure-shell-launcher.ps1" $shellLauncherScript -Force
Set-WorkstationCertificatePermissions
$env:MASTER_GRPC_ADDRESS = $masterGrpcAddress
$env:MASTER_CA_FILE = Join-Path $certs "ca.crt"
$env:WORKSTATION_CERT_FILE = Join-Path $certs "%s.crt"
$env:WORKSTATION_KEY_FILE = Join-Path $certs "%s.key"
& $agentPath --validate-config
if ($LASTEXITCODE -ne 0) {
    throw "Workstation configuration validation failed. Check the Master address and the bundled certificate files."
}

if ($TestMode) {
    Start-Process -FilePath $agentPath -WorkingDirectory $root
} else {
    [Environment]::SetEnvironmentVariable("MASTER_CA_FILE", $env:MASTER_CA_FILE, "Machine")
    [Environment]::SetEnvironmentVariable("WORKSTATION_CERT_FILE", $env:WORKSTATION_CERT_FILE, "Machine")
    [Environment]::SetEnvironmentVariable("WORKSTATION_KEY_FILE", $env:WORKSTATION_KEY_FILE, "Machine")
    [Environment]::SetEnvironmentVariable("MASTER_GRPC_ADDRESS", $masterGrpcAddress, "Machine")

    sc.exe create $serviceName binPath= "$agentPath" start= auto obj= LocalSystem | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Unable to create the $serviceName service."
    }
    $serviceEnvironment = @(
        "MASTER_GRPC_ADDRESS=$masterGrpcAddress",
        "MASTER_CA_FILE=$env:MASTER_CA_FILE",
        "WORKSTATION_CERT_FILE=$env:WORKSTATION_CERT_FILE",
        "WORKSTATION_KEY_FILE=$env:WORKSTATION_KEY_FILE"
    )
    New-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Services\$serviceName" -Name Environment -PropertyType MultiString -Value $serviceEnvironment -Force | Out-Null
    sc.exe description $serviceName "Maintains the authenticated Lab Management workstation connection." | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Unable to configure the $serviceName service description."
    }
    try {
        Start-Service -Name $serviceName -ErrorAction Stop
    } catch {
        $serviceDetails = (& sc.exe queryex $serviceName 2>&1 | Out-String).Trim()
        $serviceEvents = Get-WinEvent -FilterHashtable @{
            LogName = "System"
            ProviderName = "Service Control Manager"
            StartTime = (Get-Date).AddMinutes(-5)
        } -MaxEvents 40 -ErrorAction SilentlyContinue |
            Where-Object { $_.Message -match [regex]::Escape($serviceName) } |
            Select-Object -First 3 |
            ForEach-Object { "Event $($_.Id) at $($_.TimeCreated): $($_.Message)" }
        $eventDetails = $serviceEvents -join [Environment]::NewLine
        if ([string]::IsNullOrWhiteSpace($eventDetails)) {
            $eventDetails = "No matching Service Control Manager events were found."
        }
        throw ("Windows could not start {0}.{1}{2}{1}{3}{1}{4}" -f $serviceName, [Environment]::NewLine, $serviceDetails, $eventDetails, $_.Exception.Message)
    }

    $startupShortcut = Join-Path (Join-Path $env:ProgramData "Microsoft\Windows\Start Menu\Programs\Startup") "Lab Management Client.lnk"
    if (Test-Path -LiteralPath $startupShortcut) {
        Remove-Item -LiteralPath $startupShortcut -Force -ErrorAction Stop
    }

    $winlogonPath = "HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon"
    $currentShell = (Get-ItemProperty -Path $winlogonPath -Name Shell -ErrorAction SilentlyContinue).Shell
    if ($currentShell -eq $legacyClientPath) {
        Set-ItemProperty -Path $winlogonPath -Name Shell -Value "explorer.exe"
        $policyPath = "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System"
        $taskManagerDisabled = (Get-ItemProperty -Path $policyPath -Name DisableTaskMgr -ErrorAction SilentlyContinue).DisableTaskMgr
        if ($taskManagerDisabled -eq 1) {
            Remove-ItemProperty -Path $policyPath -Name DisableTaskMgr -ErrorAction Stop
        }
    }

    if ($shellLauncherFeature.State -ne "Enabled") {
        Enable-WindowsOptionalFeature -Online -FeatureName "Client-EmbeddedShellLauncher" -All -NoRestart -ErrorAction Stop | Out-Null
    }

    $profileId = "{EDB3036B-780D-487D-A375-69369D8A8F78}"
    $shellConfiguration = @"
<?xml version="1.0" encoding="utf-8"?>
<ShellLauncherConfiguration xmlns="http://schemas.microsoft.com/ShellLauncher/2018/Configuration" xmlns:V2="http://schemas.microsoft.com/ShellLauncher/2019/Configuration">
  <Profiles>
    <DefaultProfile><Shell Shell="%%SystemRoot%%\explorer.exe"/></DefaultProfile>
    <Profile Id="$profileId">
      <Shell Shell="$clientPath" V2:AppType="Desktop" V2:AllAppsFullScreen="true">
        <DefaultAction Action="RestartShell"/>
      </Shell>
    </Profile>
  </Profiles>
  <Configs>
    <Config><AutoLogonAccount/><Profile Id="$profileId"/></Config>
  </Configs>
</ShellLauncherConfiguration>
"@
    Set-Content -LiteralPath $shellLauncherConfiguration -Value $shellConfiguration -Encoding UTF8 -Force
    if (Test-Path -LiteralPath $shellLauncherResult) {
        Remove-Item -LiteralPath $shellLauncherResult -Force
    }
    $taskName = "LabManagement-ShellLauncher-" + [guid]::NewGuid().ToString("N")
    $powershellPath = Join-Path $env:SystemRoot "System32\WindowsPowerShell\v1.0\powershell.exe"
    $taskArguments = '-NoProfile -NonInteractive -ExecutionPolicy Bypass -File "' + $shellLauncherScript + '" -ConfigurationPath "' + $shellLauncherConfiguration + '" -ResultPath "' + $shellLauncherResult + '"'
    $taskAction = New-ScheduledTaskAction -Execute $powershellPath -Argument $taskArguments
    $taskPrincipal = New-ScheduledTaskPrincipal -UserId "SYSTEM" -LogonType ServiceAccount -RunLevel Highest
    try {
        Register-ScheduledTask -TaskName $taskName -Action $taskAction -Principal $taskPrincipal -Force -ErrorAction Stop | Out-Null
        Start-ScheduledTask -TaskName $taskName -ErrorAction Stop
        for ($attempt = 0; $attempt -lt 90 -and -not (Test-Path -LiteralPath $shellLauncherResult); $attempt++) {
            Start-Sleep -Seconds 1
        }
        if (-not (Test-Path -LiteralPath $shellLauncherResult)) {
            throw "Timed out applying the Shell Launcher configuration as LocalSystem."
        }
        $shellLauncherStatus = (Get-Content -LiteralPath $shellLauncherResult -Raw -ErrorAction Stop).Trim()
        if ($shellLauncherStatus -ne "OK") {
            throw "Shell Launcher configuration failed: $shellLauncherStatus"
        }
    } finally {
        for ($attempt = 0; $attempt -lt 30; $attempt++) {
            $task = Get-ScheduledTask -TaskName $taskName -ErrorAction SilentlyContinue
            if (-not $task -or $task.State -ne "Running") {
                break
            }
            Start-Sleep -Seconds 1
        }
        Unregister-ScheduledTask -TaskName $taskName -Confirm:$false -ErrorAction SilentlyContinue
    }

    $localUsersAfterSetup = @(Get-CimInstance Win32_UserAccount -Filter "LocalAccount=True" -ErrorAction Stop)
    $newLocalUsers = @($localUsersAfterSetup | Where-Object { $localUserSidsBeforeSetup -notcontains $_.SID })
    if ($newLocalUsers.Count -eq 1) {
        $kioskUserSid = $newLocalUsers[0].SID
    } elseif ($newLocalUsers.Count -eq 0 -and
        $previousKioskUserSid -and
        ($localUsersAfterSetup | Where-Object { $_.SID -eq $previousKioskUserSid })) {
        $kioskUserSid = $previousKioskUserSid
    } else {
        throw "Shell Launcher did not create exactly one dedicated kiosk account; refusing to grant certificate access or finish setup."
    }
    $adminGroupMembers = @(Get-LocalGroupMember -SID "S-1-5-32-544" -ErrorAction Stop | ForEach-Object { $_.SID.Value })
    if ($adminGroupMembers -contains $kioskUserSid) {
        throw "The generated kiosk account unexpectedly belongs to the local Administrators group."
    }
    & $icacls $root /grant "*$($kioskUserSid):(RX)" | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "Unable to grant the kiosk account read/execute access to the application directory."
    }
    foreach ($applicationDirectory in @($agentDirectory, $clientDirectory)) {
        & $icacls $applicationDirectory /grant "*$($kioskUserSid):(OI)(CI)(RX)" /T /C | Out-Null
        if ($LASTEXITCODE -ne 0) {
            throw "Unable to grant the kiosk account read/execute access to $applicationDirectory."
        }
    }
    Set-WorkstationCertificatePermissions -KioskUserSid $kioskUserSid
    New-Item -Path $installerRegistryPath -Force | Out-Null
    New-ItemProperty -Path $installerRegistryPath -Name KioskUserSid -PropertyType String -Value $kioskUserSid -Force | Out-Null
}

if ($TestMode) {
    Start-Process -FilePath $clientPath -WorkingDirectory $clientDirectory
    Write-Host "Test setup complete. The agent and client are running without persistent Windows changes."
} else {
    Write-Host "Provisioning complete. Shell Launcher will start LabClient after the required restart."
}
`, strings.ReplaceAll(masterGrpcAddress, "'", "''"), hostname, hostname, hostname, hostname, hostname, hostname)
}
