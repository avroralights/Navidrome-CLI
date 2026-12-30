# Builds navicli and installs it for the current user (Windows).
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

$installDir = Join-Path $env:LOCALAPPDATA "Programs\navicli"

# Picks up PATH changes made by installers without reopening the terminal.
function Update-SessionPath {
    $env:Path = [Environment]::GetEnvironmentVariable("Path", "Machine") + ";" +
        [Environment]::GetEnvironmentVariable("Path", "User")
}

function Install-Package($id) {
    Write-Host "Installing $id..."
    winget install -e --id $id
    if ($LASTEXITCODE -ne 0) { throw "winget could not install $id" }
    Update-SessionPath
}

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Install-Package "GoLang.Go"
}

# The winget build of mpv isn't added to PATH, so check its folder too.
$mpvInstalled = Join-Path $env:ProgramFiles "MPV Player\mpv.exe"
if (-not (Get-Command mpv -ErrorAction SilentlyContinue) -and -not (Test-Path $mpvInstalled)) {
    Install-Package "shinchiro.mpv"
}

Write-Host "Building navicli..."
New-Item -ItemType Directory -Force -Path $installDir | Out-Null
go build -o (Join-Path $installDir "navicli.exe") .
if ($LASTEXITCODE -ne 0) { throw "The build failed. Is navicli still running?" }

# Add the folder to your user PATH, leaving existing entries exactly as they are.
$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey("Environment", $true)
$userPath = [string]$key.GetValue("Path", "", "DoNotExpandEnvironmentNames")
if (($userPath -split ";") -notcontains $installDir) {
    $newPath = (@($userPath.TrimEnd(";"), $installDir) | Where-Object { $_ }) -join ";"
    $key.SetValue("Path", $newPath, "ExpandString")
    # Setting and clearing a variable tells Windows the environment changed.
    [Environment]::SetEnvironmentVariable("NAVICLI_REFRESH", "1", "User")
    [Environment]::SetEnvironmentVariable("NAVICLI_REFRESH", $null, "User")
}
$key.Close()

Write-Host "Installed to $installDir"
Write-Host "Open a new terminal and type 'navicli' to start it."
