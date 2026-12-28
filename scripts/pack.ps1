param(
    [string]$Version = "1.0.0",
    [string]$Root = "C:\Users\Administrator\WorkBuddy\2026-12-27-13-03-30\xl-duanju"
)

$ErrorActionPreference = "Stop"
$appName = "XL" + [char]0x77ED + [char]0x5267
$app = Join-Path $Root "app"
$bin = Join-Path $app "build\bin"
$dist = Join-Path $Root "dist"
$baseline = Join-Path $Root "_baseline\unpacked"
$toolsGo = Join-Path $Root "_tools\go\bin"
$wails = Join-Path $Root "_tools\bin\wails.exe"

$env:PATH = "$toolsGo;$env:PATH"
$env:GOPROXY = "https://goproxy.cn,direct"
$env:GOSUMDB = "sum.golang.google.cn"

Push-Location $app
try {
    & $wails build -platform windows/amd64 -o "$appName.exe"
    if ($LASTEXITCODE -ne 0) { throw "wails build failed" }
} finally {
    Pop-Location
}

Copy-Item -Force (Join-Path $app "resources\ffmpeg.exe") (Join-Path $bin "ffmpeg.exe")
$setup = Join-Path $baseline "MicrosoftEdgeWebview2Setup.exe"
if (Test-Path $setup) { Copy-Item -Force $setup (Join-Path $bin "MicrosoftEdgeWebview2Setup.exe") }
$hevc = Get-ChildItem -Path $baseline -Filter "HEVC*.appx" -ErrorAction SilentlyContinue | Select-Object -First 1
if ($hevc) { Copy-Item -Force $hevc.FullName (Join-Path $bin $hevc.Name) }
$readme = Get-ChildItem -Path $baseline -Filter "*.txt" -ErrorAction SilentlyContinue | Select-Object -First 1
if ($readme) { Copy-Item -Force $readme.FullName (Join-Path $bin $readme.Name) }

New-Item -ItemType Directory -Force -Path $dist | Out-Null
$zipName = "XL-Duanju-v$Version-windows-amd64.zip"
$zip = Join-Path $dist $zipName
if (Test-Path $zip) { Remove-Item -Force $zip }
Compress-Archive -Path (Join-Path $bin "*") -DestinationPath $zip -CompressionLevel Optimal

$hash = (Get-FileHash -Algorithm SHA256 -Path $zip).Hash.ToLower()
$manifest = [ordered]@{
    name = $appName
    version = $Version
    platform = "windows/amd64"
    file = $zipName
    sha256 = $hash
    size = (Get-Item $zip).Length
    ffmpeg = "bundled h264_nvenc / libx264 fallback"
    playbackEngine = "custom streaming transcode (HEVC->H.264 fMP4, progressive) + upstream native"
}
$manifest | ConvertTo-Json -Depth 4 | Set-Content -Encoding UTF8 (Join-Path $dist "manifest.json")
Write-Output "PACKED $zip"
Write-Output "SHA256 $hash"
