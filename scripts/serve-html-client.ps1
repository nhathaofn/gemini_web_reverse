[CmdletBinding()]
param(
    [string]$RuntimeUrl = "http://127.0.0.1:4992",
    [int]$Port = 4993,
    [string]$HtmlPath = "",
    [string]$RuntimeRoot = "",
    [string]$InferenceTokenFile = "",
    [string]$AdminTokenFile = ""
)

$ErrorActionPreference = "Stop"

Add-Type -AssemblyName System.Net.Http

if ($Port -lt 1 -or $Port -gt 65535) { throw "Port must be between 1 and 65535." }
$runtime = $RuntimeUrl.TrimEnd('/')
$runtimeUri = $null
if (-not [Uri]::TryCreate($runtime, [UriKind]::Absolute, [ref]$runtimeUri) -or $runtimeUri.Scheme -notin @("http", "https")) {
    throw "RuntimeUrl must be an absolute http(s) URL."
}
if ([string]::IsNullOrWhiteSpace($HtmlPath)) {
    $HtmlPath = Join-Path $PSScriptRoot "..\tools\runtime-client\runtime-client.html"
}
if ([string]::IsNullOrWhiteSpace($RuntimeRoot)) {
    $RuntimeRoot = Join-Path ([Environment]::GetFolderPath("LocalApplicationData")) "GeminiWebRuntime-TemporaryClient"
}
$RuntimeRoot = [IO.Path]::GetFullPath($RuntimeRoot)
$secretRoot = Join-Path $RuntimeRoot "secrets"
if ([string]::IsNullOrWhiteSpace($InferenceTokenFile)) { $InferenceTokenFile = Join-Path $secretRoot "runtime-inference-token" }
if ([string]::IsNullOrWhiteSpace($AdminTokenFile)) { $AdminTokenFile = Join-Path $secretRoot "runtime-admin-token" }
$resolvedHtml = (Resolve-Path -LiteralPath $HtmlPath).Path

$listener = [System.Net.HttpListener]::new()
$prefix = "http://127.0.0.1:$Port/"
$listener.Prefixes.Add($prefix)
$handler = [System.Net.Http.HttpClientHandler]::new()
$handler.AllowAutoRedirect = $false
$http = [System.Net.Http.HttpClient]::new($handler)
$http.Timeout = [TimeSpan]::FromMinutes(30)

function Write-TextResponse {
    param([System.Net.HttpListenerResponse]$Response, [int]$Status, [string]$ContentType, [byte[]]$Bytes)
    $Response.StatusCode = $Status
    $Response.ContentType = $ContentType
    $Response.ContentEncoding = [Text.Encoding]::UTF8
    $Response.ContentLength64 = $Bytes.Length
    $Response.OutputStream.Write($Bytes, 0, $Bytes.Length)
}

function Copy-UpstreamResponse {
    param([System.Net.HttpListenerResponse]$ClientResponse, [System.Net.Http.HttpResponseMessage]$UpstreamResponse)
    $ClientResponse.StatusCode = [int]$UpstreamResponse.StatusCode
    if ($UpstreamResponse.Content.Headers.ContentType) { $ClientResponse.ContentType = $UpstreamResponse.Content.Headers.ContentType.ToString() }
    foreach ($header in $UpstreamResponse.Headers) {
        if ($header.Key -notin @("Transfer-Encoding", "Content-Length", "Connection")) { $ClientResponse.Headers[$header.Key] = ($header.Value -join ", ") }
    }
    $source = $UpstreamResponse.Content.ReadAsStreamAsync().GetAwaiter().GetResult()
    try {
        $buffer = New-Object byte[] 8192
        while (($read = $source.Read($buffer, 0, $buffer.Length)) -gt 0) {
            $ClientResponse.OutputStream.Write($buffer, 0, $read)
            $ClientResponse.OutputStream.Flush()
        }
    }
    finally { $source.Dispose() }
}

function Read-ProxyToken {
    param([Parameter(Mandatory = $true)][string]$Path)
    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { throw "Runtime token file is unavailable." }
    $token = [IO.File]::ReadAllText($Path).Trim()
    if ([string]::IsNullOrWhiteSpace($token)) { throw "Runtime token file is empty." }
    return $token
}

function Proxy-RuntimeRequest {
    param([System.Net.HttpListenerContext]$Context)
    $request = $Context.Request
    $suffix = $request.Url.AbsolutePath.Substring("/runtime".Length)
    if ([string]::IsNullOrEmpty($suffix)) { $suffix = "/" }
    $target = "$runtime$suffix$($request.Url.Query)"
    $upstreamRequest = [System.Net.Http.HttpRequestMessage]::new([System.Net.Http.HttpMethod]::new($request.HttpMethod), $target)
    foreach ($name in $request.Headers.AllKeys) {
        if ($name -in @("Host", "Content-Length", "Connection", "Authorization")) { continue }
        $value = $request.Headers[$name]
        [void]$upstreamRequest.Headers.TryAddWithoutValidation($name, $value)
    }
    $tokenPath = if ($suffix -like "/internal/v1/admin/*") { $AdminTokenFile } else { $InferenceTokenFile }
    $upstreamRequest.Headers.Authorization = [System.Net.Http.Headers.AuthenticationHeaderValue]::new("Bearer", (Read-ProxyToken -Path $tokenPath))
    if ($request.HasEntityBody) {
        $memory = New-Object System.IO.MemoryStream
        try { $request.InputStream.CopyTo($memory); $body = $memory.ToArray() }
        finally { $memory.Dispose() }
        $upstreamRequest.Content = [System.Net.Http.ByteArrayContent]::new($body)
        if ($request.ContentType) { $upstreamRequest.Content.Headers.ContentType = [System.Net.Http.Headers.MediaTypeHeaderValue]::Parse($request.ContentType) }
    }
    try {
        $upstreamResponse = $http.SendAsync($upstreamRequest, [System.Net.Http.HttpCompletionOption]::ResponseHeadersRead).GetAwaiter().GetResult()
        try { Copy-UpstreamResponse -ClientResponse $Context.Response -UpstreamResponse $upstreamResponse }
        finally { $upstreamResponse.Dispose() }
    }
    finally { $upstreamRequest.Dispose() }
}

try {
    $listener.Start()
    Write-Host "HTML client: $prefix" -ForegroundColor Cyan
    Write-Host "Runtime proxy: $runtime" -ForegroundColor DarkCyan
    Write-Host "HTML client injects local service tokens; cookie/token bodies are not logged. Press Ctrl+C to stop." -ForegroundColor Yellow
    while ($listener.IsListening) {
        $context = $listener.GetContext()
        try {
            $path = $context.Request.Url.AbsolutePath
            if ($path -eq "/" -or $path -eq "/runtime-client.html") {
                Write-TextResponse -Response $context.Response -Status 200 -ContentType "text/html; charset=utf-8" -Bytes ([IO.File]::ReadAllBytes($resolvedHtml))
            }
            elseif ($path -eq "/runtime" -or $path.StartsWith("/runtime/")) {
                Proxy-RuntimeRequest -Context $context
            }
            else {
                Write-TextResponse -Response $context.Response -Status 404 -ContentType "text/plain; charset=utf-8" -Bytes ([Text.Encoding]::UTF8.GetBytes("Not found"))
            }
        }
        catch {
            try { Write-TextResponse -Response $context.Response -Status 502 -ContentType "text/plain; charset=utf-8" -Bytes ([Text.Encoding]::UTF8.GetBytes("Local proxy error")) } catch { }
        }
        finally { $context.Response.Close() }
    }
}
finally {
    if ($listener.IsListening) { $listener.Stop() }
    $listener.Close()
    $http.Dispose()
    $handler.Dispose()
}
