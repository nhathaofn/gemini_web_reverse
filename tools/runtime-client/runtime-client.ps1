[CmdletBinding()]
param(
    [ValidateSet("menu", "health", "models", "accounts", "credential", "clear-credential", "generate", "stream", "cancel")]
    [string]$Action = "menu",
    [string]$BaseUrl = "http://127.0.0.1:4982",
    [string]$Token = "",
    [string]$TokenFile = "",
    [string]$AdminToken = "",
    [string]$AdminTokenFile = "",
    [string]$AccountId = "temp-client",
    [string]$Model = "",
    [string]$Prompt = "Reply with the word OK.",
    [string]$RequestId = "",
    [int]$TimeoutSeconds = 120
)

$ErrorActionPreference = "Stop"
$script:BaseUrl = $BaseUrl.TrimEnd("/")
$script:RuntimeToken = $null
$script:AdminRuntimeToken = $null
$script:LastRequestId = $null

function Write-FlowStep {
    param(
        [Parameter(Mandatory = $true)][string]$Name,
        [string]$Detail = ""
    )

    if ([string]::IsNullOrWhiteSpace($Detail)) {
        Write-Host ("[{0}] {1}" -f (Get-Date -Format "HH:mm:ss"), $Name) -ForegroundColor Cyan
    }
    else {
        Write-Host ("[{0}] {1}: {2}" -f (Get-Date -Format "HH:mm:ss"), $Name, $Detail) -ForegroundColor Cyan
    }
}

function Get-RuntimeToken {
    if ($null -ne $script:RuntimeToken) {
        return $script:RuntimeToken
    }

    if (-not [string]::IsNullOrWhiteSpace($Token) -and -not [string]::IsNullOrWhiteSpace($TokenFile)) {
        throw "Use either -Token or -TokenFile, not both."
    }

    if (-not [string]::IsNullOrWhiteSpace($TokenFile)) {
        if (-not (Test-Path -LiteralPath $TokenFile -PathType Leaf)) {
            throw "Runtime token file was not found: $TokenFile"
        }
        $script:RuntimeToken = (Get-Content -LiteralPath $TokenFile -Raw).Trim()
        if ([string]::IsNullOrWhiteSpace($script:RuntimeToken)) {
            throw "Runtime token file is empty."
        }
        return $script:RuntimeToken
    }

    if (-not [string]::IsNullOrWhiteSpace($Token)) {
        $script:RuntimeToken = $Token.Trim()
        return $script:RuntimeToken
    }

    $secure = Read-Host "Runtime inference token (not a Gemini credential)" -AsSecureString
    $pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
    try {
        $script:RuntimeToken = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer)
    }
    finally {
        [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer)
    }

    if ([string]::IsNullOrWhiteSpace($script:RuntimeToken)) {
        throw "A runtime inference token is required for this action."
    }
    return $script:RuntimeToken
}

function Get-AdminRuntimeToken {
    if ($null -ne $script:AdminRuntimeToken) {
        return $script:AdminRuntimeToken
    }
    if (-not [string]::IsNullOrWhiteSpace($AdminToken) -and -not [string]::IsNullOrWhiteSpace($AdminTokenFile)) {
        throw "Use either -AdminToken or -AdminTokenFile, not both."
    }
    if (-not [string]::IsNullOrWhiteSpace($AdminTokenFile)) {
        if (-not (Test-Path -LiteralPath $AdminTokenFile -PathType Leaf)) {
            throw "Runtime admin token file was not found: $AdminTokenFile"
        }
        $script:AdminRuntimeToken = (Get-Content -LiteralPath $AdminTokenFile -Raw).Trim()
    }
    elseif (-not [string]::IsNullOrWhiteSpace($AdminToken)) {
        $script:AdminRuntimeToken = $AdminToken.Trim()
    }
    else {
        $secure = Read-Host "Runtime admin token" -AsSecureString
        $pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
        try {
            $script:AdminRuntimeToken = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer)
        }
        finally {
            [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer)
        }
    }
    if ([string]::IsNullOrWhiteSpace($script:AdminRuntimeToken)) {
        throw "A runtime admin token is required for credential handoff."
    }
    return $script:AdminRuntimeToken
}

function New-Headers {
    param([string]$BearerToken = "")

    $headers = @{ Accept = "application/json" }
    if (-not [string]::IsNullOrWhiteSpace($BearerToken)) {
        $headers.Authorization = "Bearer $BearerToken"
    }
    return $headers
}

function Show-Json {
    param(
        [Parameter(Mandatory = $true)][string]$Body,
        [string]$Label = "response"
    )

    if ([string]::IsNullOrWhiteSpace($Body)) {
        Write-Host "${Label}: <empty>"
        return
    }

    try {
        $formatted = $Body | ConvertFrom-Json | ConvertTo-Json -Depth 30
        Write-Host $formatted
    }
    catch {
        Write-Host "${Label}: $Body"
    }
}

function Invoke-CanonicalGet {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [string]$BearerToken = ""
    )

    $uri = "$($script:BaseUrl)$Path"
    Write-FlowStep "HTTP GET" $Path
    try {
        $response = Invoke-WebRequest -UseBasicParsing -Uri $uri -Method Get -Headers (New-Headers $BearerToken) -TimeoutSec $TimeoutSeconds
        Write-FlowStep "HTTP $($response.StatusCode)"
        Show-Json -Body $response.Content
        return $response
    }
    catch {
        throw "GET $Path failed: $($_.Exception.Message)"
    }
}

function Invoke-CanonicalPost {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$JsonBody,
        [string]$BearerToken = ""
    )

    $uri = "$($script:BaseUrl)$Path"
    Write-FlowStep "HTTP POST" $Path
    try {
        $response = Invoke-WebRequest `
            -UseBasicParsing `
            -Uri $uri `
            -Method Post `
            -Headers (New-Headers $BearerToken) `
            -ContentType "application/json" `
            -Body $JsonBody `
            -TimeoutSec $TimeoutSeconds
        Write-FlowStep "HTTP $($response.StatusCode)"
        Show-Json -Body $response.Content
        return $response
    }
    catch {
        throw "POST $Path failed: $($_.Exception.Message)"
    }
}

function Invoke-CanonicalDelete {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [string]$BearerToken = ""
    )

    $uri = "$($script:BaseUrl)$Path"
    Write-FlowStep "HTTP DELETE" $Path
    try {
        $response = Invoke-WebRequest -UseBasicParsing -Uri $uri -Method Delete -Headers (New-Headers $BearerToken) -TimeoutSec $TimeoutSeconds
        Write-FlowStep "HTTP $($response.StatusCode)"
        Show-Json -Body $response.Content
        return $response
    }
    catch {
        throw "DELETE $Path failed: $($_.Exception.Message)"
    }
}

function Read-SecureText {
    param([Parameter(Mandatory = $true)][string]$PromptText)

    $secure = Read-Host $PromptText -AsSecureString
    $pointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
    try {
        return [Runtime.InteropServices.Marshal]::PtrToStringBSTR($pointer)
    }
    finally {
        [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($pointer)
    }
}

function Invoke-SetTemporaryCredential {
    if ([string]::IsNullOrWhiteSpace($AccountId)) {
        throw "-AccountId is required for temporary credential handoff."
    }
    $cookie = $null
    $json = $null
    try {
        $cookie = Read-SecureText "Gemini cookie (input hidden)"
        $authUser = Read-Host "Gemini auth_user [0]"
        if ([string]::IsNullOrWhiteSpace($authUser)) { $authUser = "0" }
        if ($authUser -notmatch "^\d+$") { throw "auth_user must contain decimal digits only." }
        $payload = [ordered]@{ cookie = $cookie; auth_user = $authUser }
        $json = $payload | ConvertTo-Json -Depth 5 -Compress
        Write-FlowStep "credential handoff" "account_id=$AccountId"
        Invoke-CanonicalPost "/internal/v1/admin/accounts/$AccountId/temporary-credential" $json (Get-AdminRuntimeToken) | Out-Null
    }
    finally {
        $cookie = $null
        $json = $null
    }
}

function Invoke-ClearTemporaryCredential {
    if ([string]::IsNullOrWhiteSpace($AccountId)) {
        throw "-AccountId is required for temporary credential clear."
    }
    Write-FlowStep "clear temporary credential" "account_id=$AccountId"
    Invoke-CanonicalDelete "/internal/v1/admin/accounts/$AccountId/temporary-credential" (Get-AdminRuntimeToken) | Out-Null
}

function New-GenerateRequest {
    param(
        [Parameter(Mandatory = $true)][bool]$Stream
    )

    $modelSelector = [ordered]@{ mode = "policy"; value = "auto" }
    if (-not [string]::IsNullOrWhiteSpace($Model)) {
        $modelSelector = [ordered]@{ mode = "exact"; value = $Model.Trim() }
    }

    return [ordered]@{
        request_id   = "temp-client-" + [Guid]::NewGuid().ToString("N")
        account      = if ([string]::IsNullOrWhiteSpace($AccountId)) {
            [ordered]@{ mode = "auto" }
        }
        else {
            [ordered]@{ mode = "exact"; account_id = $AccountId }
        }
        model        = $modelSelector
        input        = @(
            [ordered]@{
                role  = "user"
                parts = @([ordered]@{ type = "text"; text = $Prompt })
            }
        )
        options      = [ordered]@{
            stream       = $Stream
            image_output = $false
        }
        conversation = $null
    }
}

function Invoke-Health {
    Write-FlowStep "01 process liveness"
    Invoke-CanonicalGet "/internal/v1/health/live" | Out-Null
    Write-FlowStep "02 reverse readiness"
    Invoke-CanonicalGet "/internal/v1/health/ready" | Out-Null
    Write-FlowStep "03 provider health"
    Invoke-CanonicalGet "/internal/v1/health/providers" | Out-Null
}

function Invoke-Models {
    Write-FlowStep "04 model inventory"
    Invoke-CanonicalGet "/internal/v1/models" (Get-RuntimeToken) | Out-Null
}

function Invoke-Accounts {
    Write-FlowStep "account summaries"
    Invoke-CanonicalGet "/internal/v1/accounts" (Get-RuntimeToken) | Out-Null
}

function Invoke-Generate {
    $request = New-GenerateRequest -Stream $false
    $script:LastRequestId = $request.request_id
    Write-FlowStep "05 canonical request" "request_id=$($request.request_id)"
    Write-FlowStep "06 runtime -> reverse provider" "model=$($request.model.value)"
    $json = $request | ConvertTo-Json -Depth 20
    Invoke-CanonicalPost "/internal/v1/generate" $json (Get-RuntimeToken) | Out-Null
}

function Write-SseFrame {
    param(
        [Parameter(Mandatory = $true)][hashtable]$Frame
    )

    if ($Frame.data.Count -eq 0) {
        return $false
    }

    $payload = ($Frame.data -join "`n")
    $eventName = if ([string]::IsNullOrWhiteSpace($Frame.event)) { "message" } else { $Frame.event }
    Write-Host ("event={0} id={1}" -f $eventName, $Frame.id) -ForegroundColor Yellow
    Show-Json -Body $payload -Label "data"
    return $eventName -in @("response.completed", "response.failed")
}

function Invoke-Stream {
    $request = New-GenerateRequest -Stream $true
    $script:LastRequestId = $request.request_id
    $json = $request | ConvertTo-Json -Depth 20 -Compress
    $tokenValue = Get-RuntimeToken
    $uri = "$($script:BaseUrl)/internal/v1/generate/stream"

    Write-FlowStep "05 canonical streaming request" "request_id=$($request.request_id)"
    Write-FlowStep "06 upstream byte stream" "reading SSE frames; press Ctrl+C to stop locally"

    $client = New-Object System.Net.Http.HttpClient
    $client.Timeout = [TimeSpan]::FromSeconds($TimeoutSeconds)
    $httpRequest = New-Object System.Net.Http.HttpRequestMessage([System.Net.Http.HttpMethod]::Post, $uri)
    $httpRequest.Headers.Authorization = New-Object System.Net.Http.Headers.AuthenticationHeaderValue("Bearer", $tokenValue)
    $httpRequest.Headers.Accept.Clear()
    [void]$httpRequest.Headers.Accept.Add((New-Object System.Net.Http.Headers.MediaTypeWithQualityHeaderValue("text/event-stream")))
    $httpRequest.Content = New-Object System.Net.Http.StringContent($json, [Text.Encoding]::UTF8, "application/json")

    $response = $null
    $reader = $null
    try {
        $response = $client.SendAsync($httpRequest, [System.Net.Http.HttpCompletionOption]::ResponseHeadersRead).GetAwaiter().GetResult()
        Write-FlowStep "HTTP $([int]$response.StatusCode)"
        if (-not $response.IsSuccessStatusCode) {
            $errorBody = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
            Show-Json -Body $errorBody -Label "error"
            throw "Streaming request returned HTTP $([int]$response.StatusCode)."
        }

        $reader = New-Object System.IO.StreamReader($response.Content.ReadAsStreamAsync().GetAwaiter().GetResult())
        $frame = @{ event = ""; id = ""; data = New-Object System.Collections.Generic.List[string] }
        while ($null -ne ($line = $reader.ReadLine())) {
            if ($line -eq "") {
                $terminal = Write-SseFrame -Frame $frame
                if ($terminal) {
                    Write-FlowStep "07 terminal event"
                    break
                }
                $frame = @{ event = ""; id = ""; data = New-Object System.Collections.Generic.List[string] }
                continue
            }
            if ($line.StartsWith("event:")) {
                $frame.event = $line.Substring(6).Trim()
                continue
            }
            if ($line.StartsWith("id:")) {
                $frame.id = $line.Substring(3).Trim()
                continue
            }
            if ($line.StartsWith("data:")) {
                [void]$frame.data.Add($line.Substring(5).TrimStart())
            }
        }
    }
    finally {
        if ($null -ne $reader) { $reader.Dispose() }
        if ($null -ne $response) { $response.Dispose() }
        if ($null -ne $httpRequest) { $httpRequest.Dispose() }
        if ($null -ne $client) { $client.Dispose() }
    }
}

function Invoke-Cancel {
    $id = $RequestId
    if ([string]::IsNullOrWhiteSpace($id)) {
        $id = $script:LastRequestId
    }
    if ([string]::IsNullOrWhiteSpace($id)) {
        $id = Read-Host "Request ID to cancel"
    }
    if ([string]::IsNullOrWhiteSpace($id) -or $id -notmatch "^[A-Za-z0-9._:-]+$") {
        throw "A non-empty safe request ID is required."
    }

    $script:LastRequestId = $id
    Write-FlowStep "cancel request" "request_id=$id"
    Invoke-CanonicalPost "/internal/v1/requests/$id/cancel" "{}" (Get-RuntimeToken) | Out-Null
}

function Invoke-Action {
    param([Parameter(Mandatory = $true)][string]$SelectedAction)

    switch ($SelectedAction) {
        "health"   { Invoke-Health }
        "models"   { Invoke-Models }
        "accounts" { Invoke-Accounts }
        "credential" { Invoke-SetTemporaryCredential }
        "clear-credential" { Invoke-ClearTemporaryCredential }
        "generate" { Invoke-Generate }
        "stream"   { Invoke-Stream }
        "cancel"   { Invoke-Cancel }
        default    { throw "Unsupported action: $SelectedAction" }
    }
}

if ($Action -ne "menu") {
    Invoke-Action -SelectedAction $Action
    exit 0
}

Write-Host "Gemini Web Runtime temporary client" -ForegroundColor Green
Write-Host "Base URL: $script:BaseUrl"
Write-Host "Credential handoff is admin-authenticated, in-memory, and intended only for the configured temp-client account." -ForegroundColor DarkGray

do {
    Write-Host ""
    Write-Host "1 set cookie   2 health   3 models   4 accounts   5 generate   6 stream   7 clear cookie   8 cancel   0 exit"
    $choice = Read-Host "Select"
    try {
        switch ($choice) {
            "1" { Invoke-Action "credential" }
            "2" { Invoke-Action "health" }
            "3" { Invoke-Action "models" }
            "4" { Invoke-Action "accounts" }
            "5" { Invoke-Action "generate" }
            "6" { Invoke-Action "stream" }
            "7" { Invoke-Action "clear-credential" }
            "8" { Invoke-Action "cancel" }
            "0" { break }
            default { Write-Host "Unknown selection." -ForegroundColor Yellow }
        }
    }
    catch {
        Write-Host $_.Exception.Message -ForegroundColor Red
    }
} while ($true)
