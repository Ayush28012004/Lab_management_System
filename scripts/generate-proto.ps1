$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot
$protocCommand = Get-Command protoc -ErrorAction SilentlyContinue

if ($protocCommand) {
    $protoc = $protocCommand.Source
} else {
    $knownLocations = @(
        "$env:LOCALAPPDATA\Microsoft\WinGet\Packages\Google.Protobuf_Microsoft.Winget.Source_8wekyb3d8bbwe\bin\protoc.exe",
        "$env:ChocolateyInstall\bin\protoc.exe",
        "C:\Program Files\protobuf\bin\protoc.exe"
    )
    $protoc = $knownLocations | Where-Object { Test-Path -LiteralPath $_ } | Select-Object -First 1
}

if (-not $protoc) {
    throw "protoc.exe was not found. Install Google.Protobuf with winget, then restart VS Code."
}

$goPath = go env GOPATH
$goBin = Join-Path $goPath "bin"
$env:Path = "$goBin;$env:Path"

$requiredPlugins = @("protoc-gen-go.exe", "protoc-gen-go-grpc.exe")
foreach ($plugin in $requiredPlugins) {
    if (-not (Test-Path (Join-Path $goBin $plugin))) {
        throw "$plugin was not found in $goBin. Run the two go install commands from the README."
    }
}

& $protoc `
    "--proto_path=$repoRoot\backend-go\proto" `
    "--go_out=$repoRoot\backend-go\proto" `
    "--go_opt=paths=source_relative" `
    "--go-grpc_out=$repoRoot\backend-go\proto" `
    "--go-grpc_opt=paths=source_relative" `
    "$repoRoot\backend-go\proto\lab\v1\lab.proto"

if ($LASTEXITCODE -ne 0) {
    throw "Protobuf generation failed with exit code $LASTEXITCODE."
}

Write-Output "Generated Go protobuf clients with:"
& $protoc --version
