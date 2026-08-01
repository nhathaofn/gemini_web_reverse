[CmdletBinding()]
param(
    [string]$RuntimeRoot = "",
    [string]$CredentialFile = "",
    [string]$ModelID = "",
    [string]$Prompt = "Reply with the word OK.",
    [string]$AuthUser = "0",
    [int]$Port = 4982,
    [switch]$Generate,
    [switch]$KeepRunning
)

$ErrorActionPreference = "Stop"

if ($Generate -and $env:ALLOW_LIVE_SMOKE -ne "true") {
    throw "Generate was requested, but ALLOW_LIVE_SMOKE is not true. Set it only with explicit operator authorization."
}

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
if ([string]::IsNullOrWhiteSpace($RuntimeRoot)) {
    $RuntimeRoot = Join-Path ([Environment]::GetFolderPath("LocalApplicationData")) "GeminiWebRuntime"
}
$RuntimeRoot = [IO.Path]::GetFullPath($RuntimeRoot)

if ([string]::IsNullOrWhiteSpace($CredentialFile)) {
    $CredentialFile = Join-Path $RuntimeRoot "secrets\gemini-primary.json"
}
$CredentialFile = [IO.Path]::GetFullPath($CredentialFile)

if ($AuthUser -notmatch "^\d+$") {
    throw "AuthUser must contain decimal digits only."
}
if ($Port -le 0 -or $Port -gt 65535) {
    throw "Port must be between 1 and 65535."
}

$secretRoot = Join-Path $RuntimeRoot "secrets"
$inferenceTokenPath = Join-Path $secretRoot "runtime-inference-token"
$adminTokenPath = Join-Path $secretRoot "runtime-admin-token"
$configPath = Join-Path $RuntimeRoot "runtime-local.json"
$binaryPath = Join-Path $RuntimeRoot "gemini-web-runtime.exe"
$baseURL = "http://127.0.0.1:$Port"
$runtimeProcess = $null

function Write-Utf8NoBom {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$Content
    )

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
    try {
        $random.GetBytes($bytes)
    }
    finally {
        $random.Dispose()
    }
    Write-Utf8NoBom -Path $Path -Content ([Convert]::ToBase64String($bytes))
}

function Assert-CommandSucceeded {
    param([Parameter(Mandatory = $true)][string]$Description)

    if ($LASTEXITCODE -ne 0) {
        throw "$Description failed with exit code $LASTEXITCODE."
    }
}

function Wait-ForHealthStatus {
    param(
        [Parameter(Mandatory = $true)][string]$URI,
        [Parameter(Mandatory = $true)][string]$ExpectedStatus,
        [Parameter(Mandatory = $true)]$Process,
        [int]$TimeoutSeconds = 120
    )

    $deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
    while ([DateTime]::UtcNow -lt $deadline) {
        $Process.Refresh()
        if ($Process.HasExited) {
            throw "Runtime exited before health status '$ExpectedStatus' became available."
        }

        try {
            $health = Invoke-RestMethod -Uri $URI -Method Get -ErrorAction Stop
            if ($health.status -eq $ExpectedStatus) {
                return $health
            }
        }
        catch {
            # Startup and a not-ready response are expected while bootstrap runs.
        }
        Start-Sleep -Seconds 1
    }

    throw "Timed out waiting for $URI to report status '$ExpectedStatus'."
}

try {
    New-Item -ItemType Directory -Path $secretRoot -Force | Out-Null

    if (-not (Test-Path -LiteralPath $CredentialFile -PathType Leaf)) {
        throw "Missing operator-managed Gemini credential file: $CredentialFile. Provision it separately; this helper never creates or reads credential contents."
    }

    New-TokenFile -Path $inferenceTokenPath
    New-TokenFile -Path $adminTokenPath

    $config = [ordered]@{
        runtime = [ordered]@{
            engine      = "gemini_web_reverse"
            environment = "production"
            instance_id = "gwr-local"
        }
        server = [ordered]@{
            host = "127.0.0.1"
            port = $Port
        }
        auth = [ordered]@{
            inference_token_file         = $inferenceTokenPath
            admin_token_file             = $adminTokenPath
            allow_unauthenticated_loopback = $false
        }
        accounts = @(
            [ordered]@{
                id              = "primary"
                enabled         = $true
                credential_file = $CredentialFile
                auth_user       = $AuthUser
                max_concurrency = 1
            },
            [ordered]@{
                id              = "temp-client"
                enabled         = $true
                credential_file = (Join-Path $secretRoot "temporary-client-placeholder.json")
                auth_user       = "0"
                max_concurrency = 1
            }
        )
        temporary_client = [ordered]@{
            enabled    = $true
            account_id = "temp-client"
            ttl_seconds = 1800
        }
    }
    Write-Utf8NoBom -Path $configPath -Content ($config | ConvertTo-Json -Depth 10)

    if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
        throw "Go was not found on PATH."
    }

    Write-Host "Running full Go test suite..."
    & go test ./... -count=1
    Assert-CommandSucceeded -Description "go test ./..."

    Write-Host "Building runtime binary..."
    $buildExitCode = 0
    Push-Location -LiteralPath $repoRoot
    try {
        & go build -o $binaryPath ./cmd/runtime
        $buildExitCode = $LASTEXITCODE
    }
    finally {
        Pop-Location
    }
    if ($buildExitCode -ne 0) {
        throw "go build ./cmd/runtime failed with exit code $buildExitCode."
    }

    Write-Host "Starting Gemini Web Runtime on $baseURL ..."
    $runtimeProcess = Start-Process `
        -FilePath $binaryPath `
        -ArgumentList @("-config", $configPath) `
        -WorkingDirectory $repoRoot `
        -NoNewWindow `
        -PassThru

    [void](Wait-ForHealthStatus `
        -URI "$baseURL/internal/v1/health/live" `
        -ExpectedStatus "live" `
        -Process $runtimeProcess)

    $ready = Wait-ForHealthStatus `
        -URI "$baseURL/internal/v1/health/ready" `
        -ExpectedStatus "ready" `
        -Process $runtimeProcess
    $providers = Invoke-RestMethod -Uri "$baseURL/internal/v1/health/providers" -Method Get
    if ($providers.status -ne "ready" -or $providers.engine -ne "gemini_web_reverse") {
        throw "Provider health did not report a ready gemini_web_reverse runtime."
    }

    $inferenceToken = ([IO.File]::ReadAllText($inferenceTokenPath)).Trim()
    if ([string]::IsNullOrWhiteSpace($inferenceToken)) {
        throw "Inference service token file is empty."
    }
    $headers = @{ Authorization = "Bearer $inferenceToken" }
    $models = Invoke-RestMethod -Uri "$baseURL/internal/v1/models" -Method Get -Headers $headers
    $modelList = @($models.models)
    if ($modelList.Count -eq 0) {
        throw "Runtime is ready but returned no reverse-discovered models."
    }

    Write-Host "MVP preflight passed. engine=$($models.engine), discovered_models=$($modelList.Count)"
    Write-Host "Discovered model IDs:"
    $modelList | ForEach-Object { Write-Host ("  " + $_.id) }

    if ($Generate) {
        if ([string]::IsNullOrWhiteSpace($ModelID)) {
            $modelSelector = [ordered]@{
                mode  = "policy"
                value = "auto"
            }
        }
        else {
            $modelSelector = [ordered]@{
                mode  = "exact"
                value = $ModelID
            }
        }

        $request = [ordered]@{
            request_id = "mvp-" + [Guid]::NewGuid().ToString("N")
            account    = [ordered]@{ mode = "auto" }
            model      = $modelSelector
            input      = @(
                [ordered]@{
                    role  = "user"
                    parts = @([ordered]@{ type = "text"; text = $Prompt })
                }
            )
            options = [ordered]@{
                stream       = $false
                image_output = $false
            }
            conversation = $null
        }
        $requestJSON = $request | ConvertTo-Json -Depth 10

        try {
            $response = Invoke-RestMethod `
                -Uri "$baseURL/internal/v1/generate" `
                -Method Post `
                -Headers $headers `
                -ContentType "application/json" `
                -Body $requestJSON `
                -ErrorAction Stop
        }
        catch {
            throw "Live generate request failed. Inspect the safe HTTP error locally; no response body was copied into the report."
        }

        if ($response.engine -ne "gemini_web_reverse") {
            throw "Generate returned an unexpected engine."
        }
        if ([string]::IsNullOrWhiteSpace($response.resolved_model)) {
            throw "Generate returned no resolved model."
        }

        $outputCount = @($response.output).Count
        Write-Host "MVP non-stream generate passed. requested_model=$($response.requested_model), resolved_model=$($response.resolved_model), output_parts=$outputCount"
        Write-Host "response_id/finish_reason may be absent when upstream does not provide verified values; that is expected under F-003."
    }

    if ($KeepRunning) {
        Write-Host "Runtime is running. Press Enter in this window to stop it."
        [void](Read-Host)
    }
    else {
        Write-Host "Runtime checks completed; stopping the local process."
    }
}
finally {
    if ($null -ne $runtimeProcess) {
        $runtimeProcess.Refresh()
        if (-not $runtimeProcess.HasExited) {
            Stop-Process -Id $runtimeProcess.Id -Force -ErrorAction SilentlyContinue
            $runtimeProcess.WaitForExit(5000)
        }
    }
    Remove-Variable inferenceToken, headers -ErrorAction SilentlyContinue
}
