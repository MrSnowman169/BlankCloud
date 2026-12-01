# BlankCloud installer for Windows
#   irm https://raw.githubusercontent.com/MrSnowman169/BlankCloud/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is 10x faster without the progress bar
$repo = 'MrSnowman169/BlankCloud'

function Say($text, $color = 'Cyan') { Write-Host " $text" -ForegroundColor $color }
function Has($name) { [bool](Get-Command $name -ErrorAction SilentlyContinue) }
function Find-WingetPkg($exe) {
    # a fresh winget install is not in PATH of this window yet
    Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages" -Recurse -Filter $exe -ErrorAction SilentlyContinue | Select-Object -First 1
}

Write-Host ''
Say 'BlankCloud :: digital music terminal :: installer' 'Magenta'
Write-Host ''

# 1) dependencies: mpv (audio) and yt-dlp (YouTube / SoundCloud streams)
$deps = @(
    @{ exe = 'mpv';    id = 'mpv-player.mpv-CI.MSVC' },
    @{ exe = 'yt-dlp'; id = 'yt-dlp.yt-dlp' }
)
foreach ($d in $deps) {
    if ((Has $d.exe) -or (Find-WingetPkg "$($d.exe).exe")) { Say "[ok] $($d.exe)" 'Green'; continue }
    if (-not (Has 'winget')) {
        Say "[!] $($d.exe) not found and winget is missing. Install $($d.exe) manually, then run this again." 'Yellow'
        continue
    }
    Say "installing $($d.exe)..."
    winget install --id $d.id -e --silent --accept-source-agreements --accept-package-agreements | Out-Null
    if ((Has $d.exe) -or (Find-WingetPkg "$($d.exe).exe")) { Say "[ok] $($d.exe)" 'Green' } else { Say "[!] could not install $($d.exe)" 'Yellow' }
}

# 2) BlankCloud itself: latest release binary
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$url = "https://github.com/$repo/releases/latest/download/blankcloud-windows-$arch.exe"
$tmp = Join-Path $env:TEMP "blankcloud-setup-$PID.exe"
Say "downloading $url"
Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing

# 3) the binary installs itself: %LOCALAPPDATA%\Programs\BlankCloud + PATH + Win+R (blankcloud / bcd)
& $tmp --install
Remove-Item $tmp -Force -ErrorAction SilentlyContinue

Write-Host ''
Say 'Run it:  blankcloud   (or  bcd,  or Win+R -> bcd)' 'Green'
Say 'If this window does not know the command yet, open a new terminal.' 'DarkGray'
