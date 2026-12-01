using System.Diagnostics;
using System.Net;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Security.Cryptography.X509Certificates;
using Grpc.Core;
using Grpc.Net.Client;
using Lab.V1;
using Microsoft.Extensions.DependencyInjection;
using Microsoft.Extensions.Hosting;
using Microsoft.Extensions.Logging;

if (args.Length == 1 && args[0] == "--validate-config")
{
    LabAgentWorker.ValidateConfiguration();
    return;
}

var builder = Host.CreateApplicationBuilder(args);
builder.Services.AddWindowsService(options => options.ServiceName = "LabManagementAgent");
builder.Services.AddHostedService<LabAgentWorker>();
await builder.Build().RunAsync();

internal sealed class LabAgentWorker : BackgroundService
{
    private readonly ILogger<LabAgentWorker> logger;
    private readonly string hostname = Environment.MachineName;

    public LabAgentWorker(ILogger<LabAgentWorker> logger)
    {
        this.logger = logger;
    }

    public static void ValidateConfiguration()
    {
        var address = Required("MASTER_GRPC_ADDRESS");
        if (!Uri.TryCreate(address, UriKind.Absolute, out var masterUri) ||
            masterUri.Scheme != Uri.UriSchemeHttps ||
            masterUri.Port != 8443 ||
            masterUri.AbsolutePath != "/")
        {
            throw new InvalidOperationException("MASTER_GRPC_ADDRESS must be an HTTPS address on port 8443.");
        }

        using var ca = LoadPublicCertificate(Required("MASTER_CA_FILE"));
        using var clientCertificate = LoadCertificateWithKey(
            Required("WORKSTATION_CERT_FILE"),
            Required("WORKSTATION_KEY_FILE"));
        if (!clientCertificate.HasPrivateKey)
        {
            throw new InvalidOperationException("The workstation certificate does not contain its private key.");
        }
    }

    protected override async Task ExecuteAsync(CancellationToken stoppingToken)
    {
        var address = Required("MASTER_GRPC_ADDRESS");
        var caFile = Required("MASTER_CA_FILE");
        var certFile = Required("WORKSTATION_CERT_FILE");
        var keyFile = Required("WORKSTATION_KEY_FILE");

        using var ca = LoadPublicCertificate(caFile);
        using var clientCertificate = LoadCertificateWithKey(certFile, keyFile);
        using var handler = new HttpClientHandler();
        handler.ClientCertificates.Add(clientCertificate);
        handler.ServerCertificateCustomValidationCallback = (_, certificate, chain, errors) =>
            ValidateServerCertificate(certificate, ca);
        using var channel = GrpcChannel.ForAddress(address, new GrpcChannelOptions
        {
            HttpHandler = handler
        });
        var client = new LabControl.LabControlClient(channel);

        while (!stoppingToken.IsCancellationRequested)
        {
            try
            {
                await StreamCommandsAsync(client, stoppingToken);
            }
            catch (OperationCanceledException) when (stoppingToken.IsCancellationRequested)
            {
                return;
            }
            catch (Exception exception)
            {
                logger.LogError(exception, "Workstation stream failed; retrying");
                await Task.Delay(TimeSpan.FromSeconds(5), stoppingToken);
            }
        }
    }

    private async Task StreamCommandsAsync(LabControl.LabControlClient client, CancellationToken cancellationToken)
    {
        using var stream = client.ConnectWorkstation(cancellationToken: cancellationToken);
        using var streamCancellation = CancellationTokenSource.CreateLinkedTokenSource(cancellationToken);
        var heartbeat = new Heartbeat
        {
            Hostname = hostname,
            IpAddress = GetLocalAddress(),
            OperatingSystem = Environment.OSVersion.VersionString,
            Status = "online",
            ShellState = GetWindowsShellState()
        };
        await stream.RequestStream.WriteAsync(heartbeat);
        var heartbeatTask = SendHeartbeatsAsync(
            stream.RequestStream,
            heartbeat,
            streamCancellation.Token);

        try
        {
            await foreach (var command in stream.ResponseStream.ReadAllAsync(cancellationToken))
            {
                await ExecuteCommandAsync(command, cancellationToken);
            }
        }
        finally
        {
            streamCancellation.Cancel();
            try
            {
                await stream.RequestStream.CompleteAsync();
                await heartbeatTask;
            }
            catch (OperationCanceledException) when (streamCancellation.IsCancellationRequested)
            {
            }
            catch (InvalidOperationException) when (streamCancellation.IsCancellationRequested)
            {
            }
        }
    }

    private static async Task SendHeartbeatsAsync(
        IClientStreamWriter<Heartbeat> requestStream,
        Heartbeat heartbeat,
        CancellationToken cancellationToken)
    {
        while (!cancellationToken.IsCancellationRequested)
        {
            await Task.Delay(TimeSpan.FromSeconds(5), cancellationToken);
            heartbeat.ShellState = GetWindowsShellState();
            await requestStream.WriteAsync(heartbeat);
        }
    }

    private async Task ExecuteCommandAsync(AdminCommand command, CancellationToken cancellationToken)
    {
        logger.LogInformation("Received command {Command} for {Hostname}", command.Type, hostname);
        switch (command.Type)
        {
            case AdminCommand.Types.Type.Lock:
                StartProcess("rundll32.exe", "user32.dll,LockWorkStation");
                break;
            case AdminCommand.Types.Type.Logout:
                StartProcess("shutdown.exe", "/l");
                break;
            case AdminCommand.Types.Type.Reboot:
                StartProcess("shutdown.exe", "/r /t 5");
                break;
            case AdminCommand.Types.Type.Shutdown:
                StartProcess("shutdown.exe", "/s /t 5");
                break;
            case AdminCommand.Types.Type.Install:
                InstallAllowlistedTool(command.ToolId);
                break;
            case AdminCommand.Types.Type.BlockInternet:
                StartProcess("netsh.exe", "advfirewall set allprofiles state on");
                StartProcess("netsh.exe", "advfirewall firewall add rule name=\"LabManagement-BlockInternet\" dir=out action=block enable=yes");
                break;
            case AdminCommand.Types.Type.UnblockInternet:
                StartProcess("netsh.exe", "advfirewall firewall delete rule name=\"LabManagement-BlockInternet\"");
                break;
            case AdminCommand.Types.Type.FullUninstall:
                ScheduleFullUninstall();
                break;
            case AdminCommand.Types.Type.Unlock:
            case AdminCommand.Types.Type.RestoreWindowsShell:
            case AdminCommand.Types.Type.Unspecified:
                break;
        }
        await Task.CompletedTask;
    }

    private static string GetWindowsShellState()
    {
        var sessionId = WTSGetActiveConsoleSessionId();
        if (sessionId == uint.MaxValue)
        {
            return "windows_signin";
        }

        var hasLabClient = Process.GetProcessesByName("LabClient")
            .Any(process => process.SessionId == sessionId);
        if (hasLabClient)
        {
            return string.Empty;
        }

        var hasExplorer = Process.GetProcessesByName("explorer")
            .Any(process => process.SessionId == sessionId);
        return hasExplorer ? "windows_desktop" : "windows_signin";
    }

    [DllImport("kernel32.dll")]
    private static extern uint WTSGetActiveConsoleSessionId();

    private static void ScheduleFullUninstall()
    {
        const string script = """
            $ErrorActionPreference = 'Stop'
            $root = 'C:\ProgramData\LabManagement'
            $serviceName = 'LabManagementAgent'
            $clientPaths = @(
                (Join-Path $root 'LabClient\LabClient.exe'),
                (Join-Path $root 'LabClient.exe')
            )
            $installerRegistryPath = 'HKLM:\SOFTWARE\LabManagement'
            $kioskUserSid = (Get-ItemProperty -Path $installerRegistryPath -Name KioskUserSid -ErrorAction SilentlyContinue).KioskUserSid

            $assignedAccess = Get-CimInstance -Namespace 'root\cimv2\mdm\dmmap' -ClassName MDM_AssignedAccess -ErrorAction Stop
            if ($assignedAccess -and $assignedAccess.ShellLauncher) {
                $assignedAccess.ShellLauncher = $null
                Set-CimInstance -CimInstance $assignedAccess -ErrorAction Stop | Out-Null
                $verifiedAssignedAccess = Get-CimInstance -Namespace 'root\cimv2\mdm\dmmap' -ClassName MDM_AssignedAccess -ErrorAction Stop
                if ($verifiedAssignedAccess.ShellLauncher) {
                    throw 'Windows did not remove the Shell Launcher policy; cleanup was stopped.'
                }
            }

            if ($kioskUserSid) {
                $kioskUser = Get-CimInstance Win32_UserAccount -Filter "LocalAccount=True AND SID='$kioskUserSid'" -ErrorAction Stop
                if ($kioskUser) {
                    $adminSids = @(Get-LocalGroupMember -SID 'S-1-5-32-544' -ErrorAction Stop | ForEach-Object { $_.SID.Value })
                    if ($adminSids -contains $kioskUserSid) {
                        throw 'The recorded kiosk account is an Administrator; refusing to disable it.'
                    }
                    Disable-LocalUser -Name $kioskUser.Name -ErrorAction Stop
                }
                Remove-ItemProperty -Path $installerRegistryPath -Name KioskUserSid -ErrorAction SilentlyContinue
            }

            $startupShortcut = Join-Path $env:ProgramData 'Microsoft\Windows\Start Menu\Programs\Startup\Lab Management Client.lnk'
            Remove-Item -LiteralPath $startupShortcut -Force -ErrorAction SilentlyContinue
            foreach ($name in @('MASTER_CA_FILE', 'WORKSTATION_CERT_FILE', 'WORKSTATION_KEY_FILE', 'MASTER_GRPC_ADDRESS')) {
                [Environment]::SetEnvironmentVariable($name, $null, 'Machine')
            }

            $clientProcesses = Get-CimInstance Win32_Process -Filter "Name = 'LabClient.exe'" |
                Where-Object { $_.ExecutablePath -in $clientPaths }
            foreach ($process in $clientProcesses) {
                Stop-Process -Id $process.ProcessId -Force
            }

            Set-Location $env:TEMP
            & (Join-Path $env:SystemRoot 'System32\sc.exe') stop $serviceName | Out-Null
            for ($attempt = 0; $attempt -lt 30; $attempt++) {
                if (-not (Get-Service -Name $serviceName -ErrorAction SilentlyContinue)) {
                    break
                }
                $service = Get-Service -Name $serviceName -ErrorAction SilentlyContinue
                if ($service.Status -eq 'Stopped') {
                    break
                }
                Start-Sleep -Seconds 1
            }
            $remainingService = Get-Service -Name $serviceName -ErrorAction SilentlyContinue
            if ($remainingService -and $remainingService.Status -ne 'Stopped') {
                throw "The workstation service did not stop; cleanup was not completed."
            }
            & (Join-Path $env:SystemRoot 'System32\sc.exe') delete $serviceName | Out-Null
            if ($LASTEXITCODE -ne 0) {
                throw "Unable to remove the workstation service."
            }
            Remove-Item -LiteralPath $root -Recurse -Force
            & (Join-Path $env:SystemRoot 'System32\netsh.exe') advfirewall firewall delete rule name="LabManagement-BlockInternet" | Out-Null
            & (Join-Path $env:SystemRoot 'System32\shutdown.exe') /r /t 5
            if ($LASTEXITCODE -ne 0) {
                throw 'Windows could not restart into the normal Windows sign-in experience.'
            }
            Remove-Item -LiteralPath $PSCommandPath -Force -ErrorAction SilentlyContinue
            """;

        var root = Path.Combine(
            Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData),
            "LabManagement");
        var scriptPath = Path.Combine(root, "full-uninstall.ps1");
        File.WriteAllText(scriptPath, script);
        System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo(
            "powershell.exe",
            $"-NoProfile -ExecutionPolicy Bypass -File \"{scriptPath}\"")
        {
            CreateNoWindow = true,
            UseShellExecute = false,
            WorkingDirectory = root
        });
    }

    private static bool ValidateServerCertificate(X509Certificate2? certificate, X509Certificate2 ca)
    {
        if (certificate is null)
        {
            return false;
        }

        using var chain = new X509Chain();
        chain.ChainPolicy.TrustMode = X509ChainTrustMode.CustomRootTrust;
        chain.ChainPolicy.CustomTrustStore.Add(ca);
        chain.ChainPolicy.RevocationMode = X509RevocationMode.NoCheck;
        chain.ChainPolicy.VerificationFlags = X509VerificationFlags.AllowUnknownCertificateAuthority;
        var built = chain.Build(certificate);
        return built &&
            chain.ChainElements.Count > 0 &&
            string.Equals(
                chain.ChainElements[^1].Certificate.Thumbprint,
                ca.Thumbprint,
                StringComparison.OrdinalIgnoreCase);
    }

    private static X509Certificate2 LoadCertificateWithKey(string certificateFile, string keyFile)
    {
        var certificate = LoadPublicCertificate(certificateFile);
        using var rsa = RSA.Create();
        rsa.ImportFromPem(File.ReadAllText(keyFile));
        using var withKey = certificate.CopyWithPrivateKey(rsa);
        return new X509Certificate2(
            withKey.Export(X509ContentType.Pkcs12),
            string.Empty,
            X509KeyStorageFlags.EphemeralKeySet);
    }

    private static X509Certificate2 LoadPublicCertificate(string certificateFile)
    {
        var pem = File.ReadAllText(certificateFile)
            .Replace("-----BEGIN CERTIFICATE-----", string.Empty)
            .Replace("-----END CERTIFICATE-----", string.Empty)
            .Replace("\r", string.Empty)
            .Replace("\n", string.Empty);
        return new X509Certificate2(Convert.FromBase64String(pem));
    }

    private static string GetLocalAddress()
    {
        var addresses = Dns.GetHostAddresses(Environment.MachineName);
        return addresses.FirstOrDefault(address => address.AddressFamily == System.Net.Sockets.AddressFamily.InterNetwork)?.ToString() ?? "";
    }

    private static void StartProcess(string fileName, string arguments)
    {
        System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo(fileName, arguments)
        {
            CreateNoWindow = true,
            UseShellExecute = false
        });
    }

    private static void InstallAllowlistedTool(string toolId)
    {
        if (string.IsNullOrWhiteSpace(toolId) ||
            toolId.Any(character => !(char.IsLetterOrDigit(character) || character is '.' or '_' or '-')))
        {
            throw new InvalidOperationException("The install command contains an invalid allowlisted tool ID.");
        }
        StartProcess(
            "winget.exe",
            $"install --id \"{toolId}\" --exact --silent --accept-source-agreements --accept-package-agreements");
    }

    private static string Required(string name)
    {
        var value = Environment.GetEnvironmentVariable(name);
        return string.IsNullOrWhiteSpace(value)
            ? throw new InvalidOperationException($"{name} is required")
            : value;
    }
}
