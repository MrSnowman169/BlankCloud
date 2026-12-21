# BlankCloud installer for Windows
#   irm https://raw.githubusercontent.com/MrSnowman169/BlankCloud/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is 10x faster without the progress bar
$repo = 'MrSnowman169/BlankCloud'

function Say($text, $color = 'Cyan') { Write-Host " $text" -ForegroundColor $color }
function Has($name) { [bool](Get-Command $name -ErrorAction SilentlyContinue) }
# Find-Dep looks where BlankCloud itself looks (findBin): PATH, winget's links and packages
# (a fresh winget install is not in PATH of this window yet), Program Files, scoop
function Find-Dep($exe) {
    if (Has $exe) { return $true }
    $places = @(
        "$env:LOCALAPPDATA\Microsoft\WinGet\Links\$exe.exe",
        "$env:ProgramFiles\$exe\$exe.exe",
        "$env:USERPROFILE\scoop\shims\$exe.exe"
    )
    foreach ($p in $places) { if (Test-Path $p) { return $true } }
    [bool](Get-ChildItem "$env:LOCALAPPDATA\Microsoft\WinGet\Packages" -Recurse -Filter "$exe.exe" -ErrorAction SilentlyContinue | Select-Object -First 1)
}

Write-Host ''
Say 'BlankCloud :: digital music terminal :: installer' 'Magenta'
Write-Host ''

# 1) dependencies: mpv (audio) and yt-dlp (YouTube / SoundCloud streams).
#    A package manager saying "done" is not enough: each one is looked for afterwards.
$deps = @(
    @{ exe = 'mpv';    id = 'mpv-player.mpv-CI.MSVC'; scoop = 'mpv';    hint = 'winget install mpv-player.mpv-CI.MSVC';  site = 'https://mpv.io/installation/' },
    @{ exe = 'yt-dlp'; id = 'yt-dlp.yt-dlp';          scoop = 'yt-dlp'; hint = 'winget install yt-dlp.yt-dlp';           site = 'https://github.com/yt-dlp/yt-dlp#installation' }
)
$missing = @()
foreach ($d in $deps) {
    if (Find-Dep $d.exe) { Say "[ok] $($d.exe)" 'Green'; continue }
    Say "installing $($d.exe)..."
    if (Has 'winget') {
        winget install --id $d.id -e --silent --accept-source-agreements --accept-package-agreements | Out-Null
    }
    if (-not (Find-Dep $d.exe) -and (Has 'scoop')) {   # no winget, or winget failed: scoop when it is there
        Say "trying scoop for $($d.exe)..."
        try { scoop install $d.scoop | Out-Null } catch { }
    }
    if (Find-Dep $d.exe) { Say "[ok] $($d.exe)" 'Green' } else { Say "[!] $($d.exe) is still missing (see the end)" 'Yellow'; $missing += $d }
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
if ($missing.Count -eq 0) {
    Say 'Run it:  blankcloud   (or  bcd,  or Win+R -> bcd)' 'Green'
    Say 'If this window does not know the command yet, open a new terminal.' 'DarkGray'
} else {
    # what did not install goes last and big, so it is not lost in the scrolling above
    $line = '=' * 66
    Write-Host " $line" -ForegroundColor Red
    foreach ($d in $missing) {
        if ($d.exe -eq 'mpv') {
            Write-Host ' mpv is NOT installed: BlankCloud cannot play anything without it.' -ForegroundColor Red
        } else {
            Write-Host ' yt-dlp is NOT installed: YouTube and SoundCloud will not play.' -ForegroundColor Red
        }
        Write-Host '   Install it yourself, in a new terminal:' -ForegroundColor Red
        Write-Host "       $($d.hint)" -ForegroundColor White
        Write-Host "       or: scoop install $($d.scoop)        or: $($d.site)" -ForegroundColor White
    }
    Write-Host ' BlankCloud itself is installed: start it with  blankcloud  afterwards.' -ForegroundColor Red
    Write-Host " $line" -ForegroundColor Red
}
