[CmdletBinding()]
param(
    [string]$RuntimeRoot = "",
    [int]$Port = 4992,
    [int]$ClientPort = 4993
)

$ErrorActionPreference = "Stop"

if ($Port -le 0 -or $Port -gt 65535) {
    throw "Port must be between 1 and 65535."
}
if ($ClientPort -le 0 -or $ClientPort -gt 65535) {
    throw "ClientPort must be between 1 and 65535."
}
if ($ClientPort -eq $Port) {
    throw "ClientPort must differ from the runtime Port."
}

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
if ([string]::IsNullOrWhiteSpace($RuntimeRoot)) {
    $RuntimeRoot = Join-Path ([Environment]::GetFolderPath("LocalApplicationData")) "GeminiWebRuntime-TemporaryClient"
}
$RuntimeRoot = [IO.Path]::GetFullPath($RuntimeRoot)
$secretRoot = Join-Path $RuntimeRoot "secrets"
$inferenceTokenPath = Join-Path $secretRoot "runtime-inference-token"
$adminTokenPath = Join-Path $secretRoot "runtime-admin-token"
$configPath = Join-Path $RuntimeRoot "runtime-temporary-client.json"
$binaryPath = Join-Path $RuntimeRoot "gemini-web-runtime-temporary.exe"
$placeholderPath = Join-Path $secretRoot "temporary-client-placeholder.json"
$baseURL = "http://127.0.0.1:$Port"
$runtimeProcess = $null
$clientProcess = $null

function Write-Utf8NoBom {
    param([Parameter(Mandatory = $true)][string]$Path, [Parameter(Mandatory = $true)][string]$Content)
    $encoding = [System.Text.UTF8Encoding]::new($false)
    [IO.File]::WriteAllText($Path, $Content, $encoding)
}

function New-TokenFile {
    param([Parameter(Mandatory = $true)][string]$Path)
    $existing = Get-Item -LiteralPath $Path -ErrorAction SilentlyContinue
    if ($null -ne $existing -and $existing.PSIsContainer -eq $false -and $existing.Length -gt 0) {
        return
    }
    $bytes = New-Object byte[] 32
    $random = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try { $random.GetBytes($bytes) } finally { $random.Dispose() }
    Write-Utf8NoBom -Path $Path -Content ([Convert]::ToBase64String($bytes))
}

function Wait-ForLive {
    param([Parameter(Mandatory = $true)][string]$URI, [Parameter(Mandatory = $true)]$Process)
    $deadline = [DateTime]::UtcNow.AddSeconds(60)
    while ([DateTime]::UtcNow -lt $deadline) {
        $Process.Refresh()
        if ($Process.HasExited) { throw "Temporary runtime exited before liveness was available." }
        try {
            $health = Invoke-RestMethod -Uri $URI -Method Get -ErrorAction Stop
            if ($health.status -eq "live") { return }
        }
        catch { }
        Start-Sleep -Milliseconds 500
    }
    throw "Timed out waiting for $URI."
}

try {
    New-Item -ItemType Directory -Path $secretRoot -Force | Out-Null
    New-TokenFile -Path $inferenceTokenPath
    New-TokenFile -Path $adminTokenPath

    $config = [ordered]@{
        runtime = [ordered]@{
            engine      = "gemini_web_reverse"
            environment = "production"
            instance_id = "gwr-temporary-client"
        }
        server = [ordered]@{
            host = "127.0.0.1"
            port = $Port
        }
        auth = [ordered]@{
            inference_token_file           = $inferenceTokenPath
            admin_token_file               = $adminTokenPath
            allow_unauthenticated_loopback = $false
        }
        accounts = @(
            [ordered]@{
                id              = "temp-client"
                enabled         = $true
                credential_file = $placeholderPath
                auth_user       = "0"
                max_concurrency = 1
            }
        )
        temporary_client = [ordered]@{
            enabled     = $true
            account_id  = "temp-client"
            ttl_seconds = 1800
        }
    }
    Write-Utf8NoBom -Path $configPath -Content ($config | ConvertTo-Json -Depth 10)

    if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw "Go was not found on PATH." }
    $buildExitCode = 0
    Push-Location -LiteralPath $repoRoot
    try {
        & go build -o $binaryPath .\cmd\runtime
        $buildExitCode = $LASTEXITCODE
    }
    finally {
        Pop-Location
    }
    if ($buildExitCode -ne 0) { throw "go build ./cmd/runtime failed with exit code $buildExitCode." }

    Write-Host "Starting temporary runtime on $baseURL ..." -ForegroundColor Cyan
    $runtimeProcess = Start-Process -FilePath $binaryPath -ArgumentList @("-config", $configPath) -WorkingDirectory $repoRoot -NoNewWindow -PassThru
    Wait-ForLive -URI "$baseURL/internal/v1/health/live" -Process $runtimeProcess

    $clientScript = Join-Path $repoRoot "scripts\serve-html-client.ps1"
    $clientProcess = Start-Process -FilePath "powershell.exe" -ArgumentList @(
        "-NoProfile",
        "-ExecutionPolicy", "Bypass",
        "-File", $clientScript,
        "-RuntimeUrl", $baseURL,
        "-Port", $ClientPort,
        "-RuntimeRoot", $RuntimeRoot
    ) -WorkingDirectory $repoRoot -WindowStyle Hidden -PassThru
    Start-Sleep -Milliseconds 400
    $clientProcess.Refresh()
    if ($clientProcess.HasExited) { throw "HTML client proxy exited before it was ready." }

    Write-Host "Temporary runtime is live. It is expected to be NOT READY until cookie handoff." -ForegroundColor Yellow
    Write-Host "Browser client: http://127.0.0.1:$ClientPort/" -ForegroundColor Cyan
    Write-Host "Open the browser client, paste the cookie, then press Enter here to stop runtime."
    [void](Read-Host)
}
finally {
    if ($null -ne $clientProcess) {
        $clientProcess.Refresh()
        if (-not $clientProcess.HasExited) {
            Stop-Process -Id $clientProcess.Id -Force -ErrorAction SilentlyContinue
            $clientProcess.WaitForExit(5000)
        }
    }
    if ($null -ne $runtimeProcess) {
        $runtimeProcess.Refresh()
        if (-not $runtimeProcess.HasExited) {
            Stop-Process -Id $runtimeProcess.Id -Force -ErrorAction SilentlyContinue
            $runtimeProcess.WaitForExit(5000)
        }
    }
}
