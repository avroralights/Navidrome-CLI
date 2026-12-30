# Removes navicli, and optionally your saved data (Windows).
$ErrorActionPreference = "Stop"

$installDir = Join-Path $env:LOCALAPPDATA "Programs\navicli"
$dataDir = Join-Path $env:LOCALAPPDATA "Navidrome-CLI"
$program = Join-Path $installDir "navicli.exe"

if (Get-Process navicli -ErrorAction SilentlyContinue) {
    throw "navicli is still running. Close it and run this again."
}

if (Test-Path $program) {
    Remove-Item $program -Force
    Write-Host "Removed $program"
} else {
    Write-Host "navicli is not installed in $installDir"
}
# Remove the folder only if nothing else is in it.
if ((Test-Path $installDir) -and -not (Get-ChildItem $installDir -Force)) {
    Remove-Item $installDir
}

# Take the folder off your user PATH, leaving other entries exactly as they are.
$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey("Environment", $true)
$userPath = [string]$key.GetValue("Path", "", "DoNotExpandEnvironmentNames")
$entries = $userPath -split ";"
if ($entries -contains $installDir) {
    $newPath = ($entries | Where-Object { $_ -and $_ -ne $installDir }) -join ";"
    $key.SetValue("Path", $newPath, "ExpandString")
    # Setting and clearing a variable tells Windows the environment changed.
    [Environment]::SetEnvironmentVariable("NAVICLI_REFRESH", "1", "User")
    [Environment]::SetEnvironmentVariable("NAVICLI_REFRESH", $null, "User")
}
$key.Close()

if (Test-Path $dataDir) {
    $answer = Read-Host "Also delete your saved profiles, settings and queue? [y/N]"
    if ($answer -match "^(y|yes)$") {
        # Only the app's own files, in case you keep other things here.
        foreach ($name in "profiles.json", "settings.json", "queue.json", "queue.json.tmp") {
            $file = Join-Path $dataDir $name
            if (Test-Path $file) { Remove-Item $file -Force }
        }
        if (-not (Get-ChildItem $dataDir -Force)) { Remove-Item $dataDir }
        Write-Host "Deleted your saved data."
    } else {
        Write-Host "Kept your data in $dataDir"
    }
}

Write-Host "Go and mpv were left installed."
