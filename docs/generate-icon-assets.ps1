<# .SYNOPSIS
    Regenerates the runtime icon parts from resources/icon.svg:
    icon-base.png and icon-base-dark.png (the rounded background for the light
    and dark appearance) and icon-accent.png (accent mask, with the background
    Go wordmark kept translucent). Requires Chrome or Edge, as
    generate-icon.ps1 does.

    The SVGs render on a transparent page: headless screenshots keep their
    alpha, so the masks need no background keying.
#>

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Find-Browser {
    $candidates = @(
        "$env:ProgramFiles\Google\Chrome\Application\chrome.exe",
        "${env:ProgramFiles(x86)}\Google\Chrome\Application\chrome.exe",
        "$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe",
        "${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe"
    )
    foreach ($c in $candidates) { if (Test-Path $c) { return $c } }
    throw 'no browser'
}
$browser = Find-Browser
$tmpDir = Join-Path (Get-Location) 'resources\.render'
New-Item -ItemType Directory -Force -Path $tmpDir | Out-Null

function Render-Svg([string]$svgText, [int]$size, [string]$outPng) {
    $g = [guid]::NewGuid().ToString('N')
    $htmlPath = Join-Path $tmpDir ("r_" + $g + ".html")
    $renderTmp = Join-Path $tmpDir ("r_" + $g + ".png")
    $html = "<!DOCTYPE html><html><head><meta charset=`"utf-8`"><style>html,body{margin:0;padding:0;background:transparent;overflow:hidden}</style></head><body style='margin:0;padding:0'>$svgText</body></html>"
    [System.IO.File]::WriteAllText($htmlPath, $html, (New-Object System.Text.UTF8Encoding($false)))
    & $browser --headless --disable-gpu --hide-scrollbars --screenshot="$($renderTmp.Replace('\','/'))" --window-size=$size,$size --force-device-scale-factor=1 --default-background-color=00000000 --virtual-time-budget=3000 "file:///$($htmlPath.Replace('\','/'))"
    $seen = $false
    for ($i = 0; $i -lt 30; $i++) {
        if (Test-Path $renderTmp) { $seen = $true; break }
        Start-Sleep -Milliseconds 500
    }
    Remove-Item $htmlPath -Force -ErrorAction SilentlyContinue
    if (-not $seen) { throw "render failed: $outPng" }
    Copy-Item -Path $renderTmp -Destination $outPng -Force
    Remove-Item $renderTmp -Force -ErrorAction SilentlyContinue
}

$iconSvg = Get-Content 'resources\icon.svg' -Raw
$baseSvg = @'
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="512" height="512">
  <defs>
    <linearGradient id="tile" x1="16" y1="16" x2="240" y2="240" gradientUnits="userSpaceOnUse">
      <stop offset="0" stop-color="#E5E9EF"/>
      <stop offset="1" stop-color="#C6CFDC"/>
    </linearGradient>
  </defs>
  <rect x="16" y="16" width="224" height="224" rx="27" fill="url(#tile)"/>
  <rect x="28" y="28" width="200" height="200" rx="15" fill="#FFFFFF"/>
</svg>
'@
$baseDarkSvg = @'
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="512" height="512">
  <rect x="16" y="16" width="224" height="224" rx="27" fill="#3a3a3e"/>
  <rect x="28" y="28" width="200" height="200" rx="15" fill="#1c1c1f"/>
</svg>
'@
$accentSvg = $iconSvg -replace '(?m)^\s*<rect[^>]*fill="url\(#tile\)"[^>]*/>\s*$', '' -replace '(?m)^\s*<rect[^>]*fill="#FFFFFF"[^>]*/>\s*$', '' -replace 'fill="#199BDF"', 'fill="#ffffff"' -replace 'stroke="url\(#arrow\)"', 'stroke="#ffffff"'
Render-Svg $baseSvg 512 'resources\icon-base.png'
Render-Svg $baseDarkSvg 512 'resources\icon-base-dark.png'
Render-Svg $accentSvg 512 'resources\icon-accent.png'
"done"
