package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestWriteProvisioningBundleContainsRequiredFiles(t *testing.T) {
	root := t.TempDir()
	caCertPath := filepath.Join(root, "ca.crt")
	caKeyPath := filepath.Join(root, "ca.key")
	writeTestCA(t, caCertPath, caKeyPath)

	agentPath := filepath.Join(root, "agent", "LabAgent.exe")
	clientPath := filepath.Join(root, "client", "LabClient.exe")
	writeTestFile(t, agentPath, []byte("agent"))
	writeTestFile(t, clientPath, []byte("client"))
	writeTestFile(t, filepath.Join(filepath.Dir(agentPath), "Microsoft.Extensions.Logging.Abstractions.dll"), []byte("agent logging dependency"))
	writeTestFile(t, filepath.Join(filepath.Dir(clientPath), "Microsoft.Extensions.Logging.Abstractions.dll"), []byte("client logging dependency"))
	t.Setenv("TLS_CLIENT_CA_FILE", caCertPath)
	t.Setenv("TLS_CLIENT_CA_KEY_FILE", caKeyPath)
	t.Setenv("LAB_AGENT_EXECUTABLE", agentPath)
	t.Setenv("LAB_CLIENT_EXECUTABLE", clientPath)

	response := httptest.NewRecorder()
	if err := writeProvisioningBundle(response, "TEST-PC", "https://master.example:8443"); err != nil {
		t.Fatalf("writeProvisioningBundle() error = %v", err)
	}
	if got := response.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("Content-Type = %q, want application/zip", got)
	}
	if got := response.Header().Get("Content-Disposition"); got != `attachment; filename="TEST-PC-lab-agent.zip"` {
		t.Fatalf("Content-Disposition = %q, want workstation ZIP attachment", got)
	}
	if got := response.Header().Get("Content-Length"); got != strconv.Itoa(response.Body.Len()) {
		t.Fatalf("Content-Length = %q, want %d", got, response.Body.Len())
	}

	bundle, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil {
		t.Fatalf("open generated bundle: %v", err)
	}
	contents := make(map[string]string, len(bundle.File))
	for _, file := range bundle.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatalf("open %s: %v", file.Name, err)
		}
		data, err := io.ReadAll(reader)
		reader.Close()
		if err != nil {
			t.Fatalf("read %s: %v", file.Name, err)
		}
		contents[file.Name] = string(data)
	}
	for _, name := range []string{
		"ca.crt",
		"TEST-PC.crt",
		"TEST-PC.key",
		"README-Install.txt",
		"setup-lab-agent.ps1",
		"configure-shell-launcher.ps1",
		"Install-LabAgent.cmd",
		"LabAgent/LabAgent.exe",
		"LabAgent/Microsoft.Extensions.Logging.Abstractions.dll",
		"LabClient/LabClient.exe",
		"LabClient/Microsoft.Extensions.Logging.Abstractions.dll",
	} {
		if _, ok := contents[name]; !ok {
			t.Errorf("bundle is missing %q", name)
		}
	}
	if contents["LabAgent/Microsoft.Extensions.Logging.Abstractions.dll"] != "agent logging dependency" ||
		contents["LabClient/Microsoft.Extensions.Logging.Abstractions.dll"] != "client logging dependency" {
		t.Error("bundle must preserve each application's dependency files in its own directory")
	}
	if _, ok := contents["ca.key"]; ok {
		t.Error("bundle must not contain the CA private key")
	}
	script := contents["setup-lab-agent.ps1"]
	if !strings.Contains(script, "param([switch]$TestMode)") ||
		!strings.Contains(script, `$masterGrpcAddress = 'https://master.example:8443'`) ||
		!strings.Contains(script, "Client-EmbeddedShellLauncher") ||
		!strings.Contains(contents["configure-shell-launcher.ps1"], "MDM_AssignedAccess") ||
		!strings.Contains(script, "New-ScheduledTaskPrincipal -UserId \"SYSTEM\"") ||
		!strings.Contains(script, "<AutoLogonAccount/>") ||
		!strings.Contains(script, "RestartShell") ||
		!strings.Contains(script, "Test-NetConnection") ||
		!strings.Contains(script, "Windows 11 (Education|Enterprise)") ||
		strings.Contains(script, "CreateShortcut") ||
		strings.Contains(script, `-Name "DisableTaskMgr" -Value 1`) ||
		strings.Contains(script, `-Name "Shell" -Value "$root\LabClient.exe"`) {
		t.Error("setup script must configure a verified Windows Education/Enterprise Shell Launcher kiosk")
	}
	if !strings.Contains(script, `$agentPath = Join-Path $agentDirectory "LabAgent.exe"`) ||
		!strings.Contains(script, `$clientPath = Join-Path $clientDirectory "LabClient.exe"`) ||
		!strings.Contains(script, `Copy-Item "$PSScriptRoot\LabAgent\*" $agentDirectory`) ||
		!strings.Contains(script, `Copy-Item "$PSScriptRoot\LabClient\*" $clientDirectory`) ||
		!strings.Contains(script, `-in $clientPaths`) ||
		!strings.Contains(script, `sc.exe create $serviceName binPath= "$agentPath"`) ||
		!strings.Contains(script, "AutoLogonAccount") ||
		!strings.Contains(script, "KioskUserSid") {
		t.Error("installer must keep each app's dependencies separate and stop legacy client processes")
	}
	if !strings.Contains(script, "icacls.exe") ||
		!strings.Contains(script, `$icacls $certs /inheritance:r /grant:r`) ||
		!strings.Contains(script, "& $agentPath --validate-config") ||
		!strings.Contains(script, "Service Control Manager") ||
		!strings.Contains(script, `$takeown /F $certs /R /A /D Y`) ||
		!strings.Contains(script, `$directoryGrants += "*$($KioskUserSid):RX"`) ||
		!strings.Contains(script, `$fileGrants += "*$($KioskUserSid):R"`) ||
		!strings.Contains(script, `$inheritedGrants += "*$($KioskUserSid):(OI)(CI)R"`) ||
		!strings.Contains(script, `/grant:r $fileGrants /T /C`) ||
		strings.Contains(script, `S-1-5-32-545`) ||
		!strings.Contains(script, `Where-Object { $_.Name -ne "ca.crt"`) ||
		!strings.Contains(contents["README-Install.txt"], "restarts automatically") ||
		!strings.Contains(contents["README-Install.txt"], "existing Windows Administrator account") {
		t.Error("bundle must secure certificate permissions, remove stale identity keys, validate configuration, report errors, and explain kiosk setup")
	}
	takeOwnership := strings.Index(script, `& $takeown /F $certs /R /A /D Y`)
	repairPermissions := strings.Index(script, "    Set-WorkstationCertificatePermissions\n    Get-ChildItem -LiteralPath $certs")
	removeStaleCredentials := strings.Index(script, `Remove-Item -Force -ErrorAction Stop`)
	if takeOwnership < 0 || repairPermissions < 0 || removeStaleCredentials < 0 ||
		takeOwnership >= repairPermissions || repairPermissions >= removeStaleCredentials {
		t.Error("installer must take ownership and repair certificate ACLs before removing stale credentials")
	}
	stopClient := strings.Index(script, "Stop-Process -Id $process.ProcessId")
	stopService := strings.Index(script, "Stop-Service -Name $serviceName")
	copyAgent := strings.Index(script, `Copy-Item "$PSScriptRoot\LabAgent\*"`)
	masterPreflight := strings.Index(script, "Test-NetConnection")
	if stopClient < 0 || stopService < 0 || copyAgent < 0 ||
		stopClient >= copyAgent || stopService >= copyAgent {
		t.Error("installer must stop the previous client and agent before replacing files for a Master switch")
	}
	if masterPreflight < 0 || masterPreflight >= stopClient {
		t.Error("installer must verify Master network reachability before stopping an existing installation")
	}
	if launcher := contents["Install-LabAgent.cmd"]; !strings.Contains(launcher, "setup-lab-agent.ps1") ||
		!strings.Contains(launcher, "-Verb RunAs") ||
		!strings.Contains(launcher, "-Wait -PassThru") ||
		!strings.Contains(launcher, "exit $child.ExitCode") ||
		!strings.Contains(launcher, "configure-shell-launcher.ps1") ||
		!strings.Contains(launcher, "shutdown.exe /r /t 5") ||
		!strings.Contains(launcher, ":missingfiles") ||
		!strings.Contains(launcher, `if not exist "%~dp0LabAgent\LabAgent.exe" goto missingfiles`) {
		t.Error("launcher must validate extracted files, elevate, wait for setup, restart, and propagate its exit code")
	}
	systemScript := contents["configure-shell-launcher.ps1"]
	if !strings.Contains(systemScript, "MDM_AssignedAccess") ||
		!strings.Contains(systemScript, "HtmlEncode") ||
		!strings.Contains(systemScript, "LocalSystem") && !strings.Contains(script, "New-ScheduledTaskPrincipal -UserId \"SYSTEM\"") {
		t.Error("bundle must configure Shell Launcher through the SYSTEM-only MDM Bridge provider")
	}
}

func TestValidateMasterGRPCAddress(t *testing.T) {
	tests := []struct {
		name    string
		address string
		want    string
	}{
		{name: "valid", address: "https://master.example:8443/", want: "https://master.example:8443"},
		{name: "missing TLS", address: "http://master.example:8443"},
		{name: "wrong port", address: "https://master.example:8080"},
		{name: "credentials", address: "https://admin:secret@master.example:8443"},
		{name: "path", address: "https://master.example:8443/api"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := validateMasterGRPCAddress(test.address)
			if test.want == "" {
				if err == nil {
					t.Fatalf("validateMasterGRPCAddress(%q) unexpectedly succeeded", test.address)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateMasterGRPCAddress(%q) error = %v", test.address, err)
			}
			if got != test.want {
				t.Fatalf("validateMasterGRPCAddress(%q) = %q, want %q", test.address, got, test.want)
			}
		})
	}
}

func TestProvisionedServiceNameMatchesLabAgent(t *testing.T) {
	programPath := filepath.Join("..", "..", "..", "client-dotnet", "LabAgent", "Program.cs")
	program, err := os.ReadFile(programPath)
	if err != nil {
		t.Fatalf("read LabAgent service configuration: %v", err)
	}
	const serviceName = "LabManagementAgent"
	script := provisioningScript("TEST-PC", "https://master.example:8443")
	if !strings.Contains(string(program), `options.ServiceName = "`+serviceName+`"`) ||
		!strings.Contains(script, `$serviceName = "`+serviceName+`"`) {
		t.Fatalf("Windows service name must be %q in both the LabAgent and installer", serviceName)
	}
	if !strings.Contains(string(program), `Join-Path $root 'LabClient\LabClient.exe'`) ||
		!strings.Contains(string(program), `Join-Path $root 'LabClient.exe'`) ||
		!strings.Contains(string(program), `Where-Object { $_.ExecutablePath -in $clientPaths }`) {
		t.Fatal("full uninstall must recognize both the separated and legacy client locations")
	}
}

func TestProvisioningScriptParsesAsPowerShell(t *testing.T) {
	powershell, err := exec.LookPath("pwsh")
	if err != nil {
		powershell, err = exec.LookPath("powershell.exe")
	}
	if err != nil {
		t.Skip("PowerShell is not installed")
	}

	root := t.TempDir()
	parserPath := filepath.Join(root, "parse.ps1")
	parser := `$tokens = $null
$errors = $null
[System.Management.Automation.Language.Parser]::ParseFile($args[0], [ref]$tokens, [ref]$errors) | Out-Null
if ($errors.Count -gt 0) {
    $errors | ForEach-Object { [Console]::Error.WriteLine($_.ToString()) }
    exit 1
}
`
	if err := os.WriteFile(parserPath, []byte(parser), 0600); err != nil {
		t.Fatalf("write PowerShell parser: %v", err)
	}
	for name, content := range map[string]string{
		"setup-lab-agent.ps1":          provisioningScript("TEST-PC", "https://master.example:8443"),
		"configure-shell-launcher.ps1": shellLauncherSystemScript(),
	} {
		scriptPath := filepath.Join(root, name)
		if err := os.WriteFile(scriptPath, []byte(content), 0600); err != nil {
			t.Fatalf("write generated %s: %v", name, err)
		}
		command := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-File", parserPath, scriptPath)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("generated %s is invalid PowerShell: %v\n%s", name, err, output)
		}
	}
}

func TestProvisioningLauncherReportsIncompleteBundle(t *testing.T) {
	commandPrompt, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Skip("cmd.exe is not installed")
	}

	root := t.TempDir()
	launcherPath := filepath.Join(root, "Install-LabAgent.cmd")
	if err := os.WriteFile(launcherPath, []byte(provisioningLauncher()), 0600); err != nil {
		t.Fatalf("write generated launcher: %v", err)
	}
	output, err := exec.Command(commandPrompt, "/d", "/c", launcherPath).CombinedOutput()
	if err == nil {
		t.Fatal("launcher unexpectedly succeeded without the extracted setup files")
	}
	if !strings.Contains(string(output), "Extract the entire ZIP") {
		t.Fatalf("launcher did not explain how to fix an incomplete bundle:\n%s", output)
	}
}

func writeTestCA(t *testing.T, certificatePath, keyPath string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test CA"},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create CA certificate: %v", err)
	}
	writeTestFile(t, certificatePath, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: certificateDER,
	}))
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("encode CA key: %v", err)
	}
	writeTestFile(t, keyPath, pem.EncodeToMemory(&pem.Block{
		Type: "PRIVATE KEY", Bytes: keyDER,
	}))
}

func writeTestFile(t *testing.T, path string, contents []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatalf("create directory for %s: %v", path, err)
	}
	if err := os.WriteFile(path, contents, 0600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
