$ErrorActionPreference = "Stop"

$root = Split-Path -Parent $PSScriptRoot
$publishRoot = Join-Path $root "client-dotnet\publish"
$publishSettings = @(
    @{ Project = "LabAgent"; File = "LabAgent.exe" },
    @{ Project = "LabClient"; File = "LabClient.exe" }
)

foreach ($setting in $publishSettings) {
    $project = Join-Path $root "client-dotnet\$($setting.Project)\$($setting.Project).csproj"
    $output = Join-Path $publishRoot $setting.Project
    if (Test-Path -LiteralPath $output -PathType Leaf) {
        throw "Expected the workstation publish path to be a directory: $output"
    }
    if (Test-Path -LiteralPath $output -PathType Container) {
        Write-Host "Removing stale published files from $output..."
        Remove-Item -LiteralPath $output -Recurse -Force
    }
    New-Item -ItemType Directory -Path $output -Force | Out-Null

    Write-Host "Publishing self-contained $($setting.Project) for Windows x64..."
    & dotnet publish $project -c Release -r win-x64 --self-contained true -o $output
    if ($LASTEXITCODE -ne 0) {
        throw "Publishing $($setting.Project) failed with exit code $LASTEXITCODE."
    }

    $executable = Join-Path $output $setting.File
    if (-not (Test-Path -LiteralPath $executable -PathType Leaf)) {
        throw "Publish completed but the expected executable is missing: $executable"
    }
    foreach ($runtimeFile in @("hostfxr.dll", "hostpolicy.dll", "coreclr.dll")) {
        if (-not (Test-Path -LiteralPath (Join-Path $output $runtimeFile) -PathType Leaf)) {
            throw "The $($setting.Project) publish is missing self-contained runtime file $runtimeFile."
        }
    }
}

Write-Host "Both workstation applications are published with the .NET runtime included."
