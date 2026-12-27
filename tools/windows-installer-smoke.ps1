# Installs the Windows installer (tools/package-windows.sh's) for the
# account that runs it, as a user would, and checks what it does (ADR 0177):
# the files under %LOCALAPPDATA%\Programs\Nushi, the Start menu shortcut and
# its AppUserModelID, the uninstaller's entry in HKCU; an upgrade over it
# with its daemon running, which the installer stops by the daemon's stop
# event; an uninstall refused while the app is open (a stand-in program at
# nushi.exe's path), then one with the daemon running, which removes all of
# it, and Start at login's entry, the app id's registration and its
# activator the app writes, and leaves the data folder. CI's only: it
# changes that account's Start menu, Apps and Run key, which a runner
# throws away. The daemon it starts has a data folder of its own under
# RUNNER_TEMP.
# Usage: pwsh tools/windows-installer-smoke.ps1 <the installer>
param([Parameter(Mandatory)][string]$Setup)
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true') {
    throw "CI only: it installs Nushi for the account that runs it"
}

$id = 'com.nushihq.Nushi'
$app = Join-Path $env:LOCALAPPDATA 'Programs\Nushi'
$shortcut = Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs\Nushi.lnk'
$uninstallKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\{218123F6-E223-4E43-B3EB-4559E4600DA6}_is1'
$data = Join-Path $env:LOCALAPPDATA 'Nushi'
$kept = Join-Path $data 'smoke-kept.txt'
$devData = Join-Path $env:RUNNER_TEMP 'nd'
$logs = Join-Path $env:RUNNER_TEMP 'setup-logs'
New-Item -ItemType Directory -Force $logs, $data | Out-Null
Set-Content $kept 'the uninstaller leaves this'

function Fail([string]$why) { throw "windows-installer-smoke: $why" }

# The processes running from the install's folder.
function Running([string]$name) {
    $path = Join-Path $app $name
    @(Get-CimInstance Win32_Process -Filter "Name = '$name'" | Where-Object { $_.ExecutablePath -eq $path })
}

# Runs the installer, or the uninstaller, silently, and returns its exit code.
function Run-Setup([string]$program, [string]$log, [string]$option) {
    $options = '/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', "/LOG=`"$logs\$log.log`""
    if ($option) { $options += $option }
    $p = Start-Process $program -ArgumentList $options -Wait -PassThru
    $p.ExitCode
}

# Starts the installed daemon on its own data folder and waits for its socket.
function Start-Daemon {
    Remove-Item -Recurse -Force $devData -ErrorAction SilentlyContinue
    $env:NUSHI_DATA = $devData
    Start-Process (Join-Path $app 'nushid.exe') -WindowStyle Hidden | Out-Null
    Remove-Item Env:NUSHI_DATA
    $sock = Join-Path $devData 'nushid.sock'
    for ($i = 0; -not (Test-Path $sock); $i++) {
        if ($i -ge 300) { Fail "the installed daemon made no socket in 30 s" }
        Start-Sleep -Milliseconds 100
    }
    if ((Running 'nushid.exe').Count -eq 0) { Fail "no nushid.exe runs from $app" }
}

# Waits for the uninstaller, which runs again from a copy of itself and
# returns at once, to have removed the install's folder.
function Wait-Gone {
    for ($i = 0; Test-Path $app; $i++) {
        if ($i -ge 600) { Fail "$app is still there 60 s after the uninstall" }
        Start-Sleep -Milliseconds 100
    }
}

if (Test-Path $app) { Fail "$app is there before the install" }

# No alternate destination, even with the directory page hidden. A first
# install must also leave a populated default folder alone.
$other = Join-Path $env:RUNNER_TEMP 'other install'
foreach ($folder in $other, $app) {
    $marker = Join-Path $folder 'data\example.txt'
    New-Item -ItemType Directory -Path (Split-Path $marker) -Force | Out-Null
    Set-Content $marker 'keep me'
    $option = if ($folder -eq $other) { '/DIR="' + $folder + '"' } else { '' }
    $code = Run-Setup $Setup ("refused-" + (Split-Path $folder -Leaf)) $option
    if ($code -eq 0 -or (Test-Path $uninstallKey)) { Fail "installed over $folder" }
    if ((Get-Content $marker) -ne 'keep me') { Fail "changed $marker" }
    Remove-Item $marker
    Remove-Item (Split-Path $marker)
    Remove-Item $folder
}

# Installed.
$code = Run-Setup $Setup 'install'
if ($code -ne 0) { Fail "the install exited $code" }
foreach ($f in 'nushi.exe', 'nushid.exe', 'flutter_windows.dll', 'vcruntime140.dll', 'unins000.exe', 'data\flutter_assets\version.json') {
    if (-not (Test-Path (Join-Path $app $f))) { Fail "no $f in $app" }
}
if (-not (Test-Path $shortcut)) { Fail "no Start menu shortcut at $shortcut" }
$target = (New-Object -ComObject WScript.Shell).CreateShortcut($shortcut).TargetPath
if ($target -ne (Join-Path $app 'nushi.exe')) { Fail "the shortcut opens $target" }
$folder = (New-Object -ComObject Shell.Application).NameSpace((Split-Path $shortcut))
$aumid = $folder.ParseName('Nushi.lnk').ExtendedProperty('System.AppUserModel.ID')
if ($aumid -ne $id) { Fail "the shortcut's AppUserModelID is '$aumid', not $id" }
$entry = Get-ItemProperty $uninstallKey -ErrorAction SilentlyContinue
if (-not $entry) { Fail "no uninstall entry at $uninstallKey" }
if ($entry.InstallLocation.TrimEnd('\') -ne $app) { Fail "the uninstall entry names $($entry.InstallLocation)" }
Write-Host "installed: $app, version $($entry.DisplayVersion)"

# If the helper can't run, uninstall must stop before removing files.
$helper = Join-Path $app 'nushid.exe'
Move-Item $helper "$helper.saved"
Set-Content $helper 'invalid executable'
Run-Setup (Join-Path $app 'unins000.exe') 'helper-refused' | Out-Null
if (-not (Test-Path (Join-Path $app 'nushi.exe'))) { Fail "uninstalled without the stop check" }
Remove-Item $helper
Move-Item "$helper.saved" $helper

# Upgraded over itself with its daemon running: the daemon is stopped by its
# stop event (its log says so), and the files are replaced.
$extra = Join-Path $app 'data\example.txt'
Set-Content $extra 'keep me'
Start-Daemon
$code = Run-Setup $Setup 'upgrade'
if ($code -ne 0) { Fail "the upgrade exited $code" }
if ((Get-Content $extra) -ne 'keep me') { Fail "upgrade changed $extra" }
Remove-Item $extra
if ((Running 'nushid.exe').Count -ne 0) { Fail "the daemon still runs after the upgrade" }
if (-not (Select-String -Quiet -SimpleMatch "the app's stop event" (Join-Path $devData 'nushid.log'))) {
    Fail "the daemon's log doesn't say its stop event stopped it"
}
Write-Host "upgraded, the daemon stopped by its stop event"

# Refused while the app is open: a program that waits stands in at
# nushi.exe's path, and the daemon is left running.
Start-Daemon
Copy-Item (Join-Path $env:SystemRoot 'System32\PING.EXE') (Join-Path $app 'nushi.exe') -Force
$standIn = Start-Process (Join-Path $app 'nushi.exe') -ArgumentList '-n', '600', '127.0.0.1' -WindowStyle Hidden -PassThru
Run-Setup (Join-Path $app 'unins000.exe') 'uninstall-refused' | Out-Null
Start-Sleep -Seconds 5
if (-not (Test-Path (Join-Path $app 'nushid.exe'))) { Fail "the uninstall went ahead with the app open" }
if ((Running 'nushid.exe').Count -eq 0) { Fail "the daemon was stopped with the app open" }
Stop-Process -Id $standIn.Id -Force
$standIn.WaitForExit()
Write-Host "uninstall refused while the app was open"

# Uninstalled with the daemon running: everything installed is gone, with
# Start at login's entry for this install and the app's id registration and
# notification activator as the app writes them; the data folders stay.
$run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$appIdKey = "HKCU:\Software\Classes\AppUserModelId\$id"
$activatorKey = 'HKCU:\Software\Classes\CLSID\{6E2A7C14-9B3D-4F58-A1E0-5C8D2B7F4A93}'
New-ItemProperty $run -Name 'Nushi daemon' -Value "`"$app\nushi.exe`" -login" -PropertyType String -Force | Out-Null
New-Item -Force $appIdKey | Out-Null
New-ItemProperty $appIdKey -Name DisplayName -Value 'Nushi' -PropertyType String -Force | Out-Null
New-ItemProperty $appIdKey -Name IconUri -Value "$app\app_icon.png" -PropertyType String -Force | Out-Null
New-Item -Force "$activatorKey\LocalServer32" -Value "`"$app\nushi.exe`"" | Out-Null
$code = Run-Setup (Join-Path $app 'unins000.exe') 'uninstall'
if ($code -ne 0) { Fail "the uninstall exited $code" }
Wait-Gone
if ((Running 'nushid.exe').Count -ne 0) { Fail "the daemon still runs after the uninstall" }
if (Test-Path $shortcut) { Fail "the shortcut is still there" }
if (Test-Path $uninstallKey) { Fail "the uninstall entry is still there" }
# The app's entries go once the files have (usPostUninstall).
function Login-Entry { Get-ItemProperty $run -Name 'Nushi daemon' -ErrorAction SilentlyContinue }
for ($i = 0; (Login-Entry) -or (Test-Path $appIdKey) -or (Test-Path $activatorKey); $i++) {
    if ($i -ge 100) { break }
    Start-Sleep -Milliseconds 100
}
if (Login-Entry) { Fail "Start at login's entry is still there" }
if (Test-Path $appIdKey) { Fail "the AppUserModelID's registration is still there" }
if (Test-Path $activatorKey) { Fail "the notifications' COM server is still there" }
if (-not (Test-Path $kept)) { Fail "the uninstall removed the data folder's files" }
if (-not (Test-Path (Join-Path $devData 'nushid.log'))) { Fail "the uninstall removed the daemon's data" }
Write-Host "uninstalled, the data folder kept"

# A different copy owns the shared notification id and COM registration.
# The login flag also has to have the exact spelling the runner accepts.
$code = Run-Setup $Setup 'reinstall'
if ($code -ne 0) { Fail "the reinstall exited $code" }
$otherLogin = '"' + $app + '\nushi.exe" -LOGIN'
$otherServer = '"' + $other + '\nushi.exe"'
New-ItemProperty $run -Name 'Nushi daemon' -Value $otherLogin -PropertyType String -Force | Out-Null
New-Item -Force $appIdKey | Out-Null
New-ItemProperty $appIdKey -Name IconUri -Value "$other\app_icon.png" -PropertyType String -Force | Out-Null
New-Item -Force "$activatorKey\LocalServer32" -Value $otherServer | Out-Null
$code = Run-Setup (Join-Path $app 'unins000.exe') 'uninstall-other'
if ($code -ne 0) { Fail "the second uninstall exited $code" }
Wait-Gone
if ((Login-Entry).'Nushi daemon' -cne $otherLogin) { Fail 'changed the other login entry' }
if ((Get-ItemPropertyValue $appIdKey IconUri) -cne "$other\app_icon.png") { Fail 'changed the other icon' }
if ((Get-Item "$activatorKey\LocalServer32").GetValue('') -cne $otherServer) { Fail 'changed the other server' }
Remove-ItemProperty $run -Name 'Nushi daemon'
Remove-Item -Recurse $appIdKey, $activatorKey
Write-Host 'kept the other registrations'
