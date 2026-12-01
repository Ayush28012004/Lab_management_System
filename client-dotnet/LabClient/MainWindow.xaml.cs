using System.Diagnostics;
using System.ComponentModel;
using System.IO;
using System.Net.Http;
using System.Security.Cryptography;
using System.Security.Cryptography.X509Certificates;
using System.Windows;
using System.Windows.Controls;
using Grpc.Core;
using Grpc.Net.Client;
using Lab.V1;

namespace LabClient;

public class ToolTileItem
{
    public string DisplayName { get; set; } = string.Empty;
    public string Description { get; set; } = string.Empty;
    public string LaunchCommand { get; set; } = string.Empty;
}

public partial class MainWindow : Window
{
    private readonly LabControl.LabControlClient client;
    private string? sessionId;
    private string currentStudentId = string.Empty;

    public MainWindow()
    {
        InitializeComponent();
        var address = Environment.GetEnvironmentVariable("MASTER_GRPC_ADDRESS") ?? "http://127.0.0.1:8443";
        client = new LabControl.LabControlClient(CreateChannel(address));
        WorkstationHostLabel.Text = Environment.MachineName;
        Loaded += async (_, _) =>
        {
            try
            {
                await ReportShellStateAsync("student_login");
            }
            catch (RpcException)
            {
                StatusText.Text = "Master is offline. Student sign-in and teacher exit require a Master connection.";
            }
        };
    }

    private static GrpcChannel CreateChannel(string address)
    {
        var caFile = Environment.GetEnvironmentVariable("MASTER_CA_FILE");
        var certificateFile = Environment.GetEnvironmentVariable("WORKSTATION_CERT_FILE");
        var keyFile = Environment.GetEnvironmentVariable("WORKSTATION_KEY_FILE");
        if (string.IsNullOrWhiteSpace(caFile) || string.IsNullOrWhiteSpace(certificateFile) ||
            string.IsNullOrWhiteSpace(keyFile))
        {
            return GrpcChannel.ForAddress(address);
        }

        var ca = LoadPublicCertificate(caFile);
        var certificate = LoadPublicCertificate(certificateFile);
        using var rsa = RSA.Create();
        rsa.ImportFromPem(File.ReadAllText(keyFile));
        using var withKey = certificate.CopyWithPrivateKey(rsa);
        var clientCertificate = new X509Certificate2(
            withKey.Export(X509ContentType.Pkcs12),
            string.Empty,
            X509KeyStorageFlags.MachineKeySet | X509KeyStorageFlags.PersistKeySet);
        var handler = new HttpClientHandler();
        handler.ClientCertificates.Add(clientCertificate);
        handler.ServerCertificateCustomValidationCallback = (_, cert, _, _) =>
            cert is not null && IsTrustedBy(cert, ca);
        return GrpcChannel.ForAddress(address, new GrpcChannelOptions { HttpHandler = handler });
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

    private static bool IsTrustedBy(X509Certificate2 certificate, X509Certificate2 ca)
    {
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

    private async void SignIn_Click(object sender, RoutedEventArgs e)
    {
        SignInButton.IsEnabled = false;
        StatusText.Foreground = System.Windows.Media.Brushes.LightSkyBlue;
        StatusText.Text = "Authenticating with Master PC...";
        try
        {
            var response = await client.LoginAsync(new LoginRequest
            {
                Credentials = new Credentials
                {
                    StudentId = StudentIdBox.Text.Trim(),
                    Password = PasswordBox.Password
                },
                WorkstationHostname = Environment.MachineName
            });

            sessionId = response.SessionId;
            currentStudentId = response.Student.StudentId;

            // Populate tile list
            var tiles = new List<ToolTileItem>();
            if (response.Tools != null && response.Tools.Count > 0)
            {
                foreach (var tool in response.Tools)
                {
                    tiles.Add(new ToolTileItem
                    {
                        DisplayName = tool.DisplayName,
                        Description = ResolveToolDescription(tool.DisplayName),
                        LaunchCommand = tool.LaunchCommand
                    });
                }
            }

            TilesItemsControl.ItemsSource = tiles;
            StudentGreetingLabel.Text = $"👤 {response.Student.FullName} ({response.Student.StudentId})";
            WorkstationHostLabel.Text = Environment.MachineName;

            LoginView.Visibility = Visibility.Collapsed;
            LauncherView.Visibility = Visibility.Visible;

            _ = ListenForCommandsAsync();
        }
        catch (Exception ex) when (ex is RpcException or HttpRequestException)
        {
            StatusText.Foreground = System.Windows.Media.Brushes.Salmon;
            StatusText.Text = "Unable to sign in. Verify student ID, password, and Master PC connectivity.";
        }
        finally
        {
            SignInButton.IsEnabled = true;
        }
    }

    private static string ResolveToolDescription(string name)
    {
        if (name.Contains("Code", StringComparison.OrdinalIgnoreCase))
            return "Code editor & development environment";
        if (name.Contains("Terminal", StringComparison.OrdinalIgnoreCase) || name.Contains("PowerShell", StringComparison.OrdinalIgnoreCase))
            return "Command line & scripting environment";
        if (name.Contains("Text", StringComparison.OrdinalIgnoreCase) || name.Contains("Notepad", StringComparison.OrdinalIgnoreCase))
            return "Lightweight scratchpad text editor";
        if (name.Contains("Temp", StringComparison.OrdinalIgnoreCase))
            return "Isolated student temporary workspace directory";
        return "Approved lab development tool";
    }

    private void LaunchTool_Click(object sender, RoutedEventArgs e)
    {
        if (sender is not Button button || button.Tag is not string command || string.IsNullOrWhiteSpace(command))
            return;

        try
        {
            if (command.Equals("temp_folder", StringComparison.OrdinalIgnoreCase) ||
                command.Contains("explorer", StringComparison.OrdinalIgnoreCase))
            {
                var folderName = string.IsNullOrWhiteSpace(currentStudentId) ? "LabStudent_Default" : $"LabStudent_{currentStudentId}";
                var studentTemp = Path.Combine(Path.GetTempPath(), folderName);
                if (!Directory.Exists(studentTemp))
                {
                    Directory.CreateDirectory(studentTemp);
                }
                Process.Start(new ProcessStartInfo("explorer.exe", studentTemp) { UseShellExecute = true });
            }
            else
            {
                Process.Start(new ProcessStartInfo(command) { UseShellExecute = true });
            }
        }
        catch (Exception ex)
        {
            MessageBox.Show($"Unable to launch tool: {ex.Message}", "Launch Error", MessageBoxButton.OK, MessageBoxImage.Warning);
        }
    }

    private async void SignOut_Click(object sender, RoutedEventArgs e)
    {
        var currentSession = sessionId;
        var studentId = currentStudentId;
        sessionId = null;
        currentStudentId = string.Empty;
        PasswordBox.Password = string.Empty;

        LauncherView.Visibility = Visibility.Collapsed;
        LoginView.Visibility = Visibility.Visible;

        StatusText.Foreground = System.Windows.Media.Brushes.LightGreen;
        try
        {
            if (!string.IsNullOrWhiteSpace(currentSession))
            {
                await client.LogoutAsync(new StudentLogoutRequest
                {
                    SessionId = currentSession,
                    WorkstationHostname = Environment.MachineName
                }, deadline: DateTime.UtcNow.AddSeconds(5));
            }
            await ReportShellStateAsync("student_login");
            StatusText.Text = "Signed out of workstation.";
        }
        catch (RpcException)
        {
            StatusText.Foreground = System.Windows.Media.Brushes.Salmon;
            StatusText.Text = $"Signed out locally, but the Master did not confirm the logout for {studentId}.";
        }
    }

    private void ToggleTeacherAccess_Click(object sender, RoutedEventArgs e)
    {
        TeacherAccessPanel.Visibility = TeacherAccessPanel.Visibility == Visibility.Visible
            ? Visibility.Collapsed
            : Visibility.Visible;
    }

    private async void TeacherExit_Click(object sender, RoutedEventArgs e)
    {
        TeacherExitButton.IsEnabled = false;
        StatusText.Foreground = System.Windows.Media.Brushes.LightSkyBlue;
        StatusText.Text = "Checking Master credentials with the Master PC...";
        try
        {
            await client.AuthorizeTeacherShellExitAsync(new TeacherShellExitRequest
            {
                Credentials = new Credentials
                {
                    StudentId = TeacherIdBox.Text.Trim(),
                    Password = TeacherPasswordBox.Password
                },
                WorkstationHostname = Environment.MachineName
            }, deadline: DateTime.UtcNow.AddSeconds(10));
            TeacherPasswordBox.Password = string.Empty;
            using var logoff = Process.Start(new ProcessStartInfo(
                Path.Combine(Environment.SystemDirectory, "shutdown.exe"), "/l")
            {
                UseShellExecute = false,
                CreateNoWindow = true
            });
            if (logoff is null)
            {
                throw new InvalidOperationException("Windows did not start the sign-out action.");
            }
            StatusText.Text = "Approved. Windows is signing out the kiosk account; use a separate Windows account at sign-in.";
        }
        catch (Exception error) when (error is Win32Exception or InvalidOperationException)
        {
            StatusText.Foreground = System.Windows.Media.Brushes.Salmon;
            var recoveryMessage = "The student session is still active.";
            try
            {
                await ReportShellStateAsync("student_session");
            }
            catch (RpcException)
            {
                recoveryMessage = "The Master could not be updated; check the Master connection.";
            }
            StatusText.Text = $"Master approved, but Windows sign-out failed: {error.Message} {recoveryMessage}";
            TeacherPasswordBox.Password = string.Empty;
        }
        catch (RpcException)
        {
            StatusText.Foreground = System.Windows.Media.Brushes.Salmon;
            StatusText.Text = "Master authorization failed. Check the Master ID/password and connection.";
            TeacherPasswordBox.Password = string.Empty;
        }
        finally
        {
            TeacherExitButton.IsEnabled = true;
        }
    }

    private async Task ReportShellStateAsync(string state)
    {
        await client.ReportWorkstationShellStateAsync(new WorkstationShellState
        {
            Hostname = Environment.MachineName,
            State = state,
            StudentId = currentStudentId
        }, deadline: DateTime.UtcNow.AddSeconds(5));
    }

    private async Task ListenForCommandsAsync()
    {
        try
        {
            using var commands = client.StreamWorkstation(new Heartbeat
            {
                Hostname = Environment.MachineName,
                OperatingSystem = Environment.OSVersion.VersionString,
                Status = "online"
            });
            await foreach (var command in commands.ResponseStream.ReadAllAsync())
            {
                if (command.Type == AdminCommand.Types.Type.Logout)
                {
                    Dispatcher.Invoke(() => SignOut_Click(this, new RoutedEventArgs()));
                }
            }
        }
        catch (RpcException)
        {
            // The shell remains responsive while the background stream reconnects on the next attempt.
        }
    }

}
