# Checks Seed's Wi-Fi on a Windows computer with a real adapter. CI's runners have
# none, so this is run by hand, in an elevated PowerShell:
#
#   $env:GOOS = "windows"; go test -c -o wifi.test.exe ./internal/wifi
#   .\scripts\windows-wifi-check.ps1 -Test .\wifi.test.exe -Adapter "Wi-Fi" -Ssid "a&b"
#
# Use a WPA2 test network, one with "&" in its name, that nothing else depends on:
# the check joins, leaves and forgets it, and the computer leaves the network it was in.
# Every step runs as this user and as SYSTEM, which is the account of Seed's service.
# Expected: PASS for every line. Compare the access points and the connection with
# Windows' own Wi-Fi window.
param(
    [Parameter(Mandatory)] [string]$Test,
    [Parameter(Mandatory)] [string]$Adapter,
    [Parameter(Mandatory)] [string]$Ssid
)

$ErrorActionPreference = "Stop"
$secure = Read-Host "Password of $Ssid" -AsSecureString
$password = [Net.NetworkCredential]::new("", $secure).Password
$results = @()

# The folder holds the password and what SYSTEM runs, so nobody else may ever have had
# a hand in it: a new name, and its rights from the start.
$name = "seed-wifi-check-" + [guid]::NewGuid()
$work = Join-Path $env:ProgramData $name
if (Test-Path $work) { throw "$work exists already" }
$rights = [Security.AccessControl.DirectorySecurity]::new()
$rights.SetSecurityDescriptorSddlForm("O:BAG:BAD:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
if ($PSVersionTable.PSEdition -eq "Core") {
    [IO.FileSystemAclExtensions]::CreateDirectory($rights, $work) | Out-Null
} else {
    [IO.Directory]::CreateDirectory($work, $rights) | Out-Null
}

function Quote([string]$text) { "'" + $text.Replace("'", "''") + "'" }

function Invoke-Step([string]$step, [string]$account) {
    $out = Join-Path $work "$step-$account.txt"
    $run = Join-Path $work "run.ps1"
    $done = Join-Path $work "$step-$account.done"
    @(
        "`$env:SEED_WIFI_STEP = $(Quote $step)"
        "`$env:SEED_WIFI_ADAPTER = $(Quote $Adapter)"
        "`$env:SEED_WIFI_SSID = $(Quote $Ssid)"
        "`$env:SEED_WIFI_PASSWORD = $(Quote $password)"
        "& $(Quote $binary) '-test.v' '-test.run' '^TestRealAdapter$' *> $(Quote $out)"
        "Set-Content $(Quote $done) `$LASTEXITCODE"
    ) | Set-Content -Encoding utf8 $run
    $shell = (Get-Process -Id $PID).Path
    $arguments = "-NoProfile -ExecutionPolicy Bypass -File `"$run`""
    if ($account -eq "user") {
        Start-Process $shell $arguments -Wait -NoNewWindow
    } else {
        $action = New-ScheduledTaskAction -Execute $shell -Argument $arguments
        $settings = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
        Register-ScheduledTask $name -Action $action -Settings $settings -User "SYSTEM" -RunLevel Highest -Force | Out-Null
        Start-ScheduledTask $name
        $until = (Get-Date).AddMinutes(3)
        while (-not (Test-Path $done) -and (Get-Date) -lt $until) { Start-Sleep 1 }
        Stop-ScheduledTask $name
        Unregister-ScheduledTask $name -Confirm:$false
    }
    Remove-Item $run
    # A test file without this test ends well too, so its own word counts.
    $passed = (Test-Path $done) -and (Get-Content $done) -eq "0" -and
        (Select-String -Quiet -SimpleMatch "--- PASS: TestRealAdapter" $out)
    if (Test-Path $out) { Get-Content $out | Write-Host } else { Write-Host "$step did not run as $account" }
    $script:results += [pscustomobject]@{ Step = $step; Account = $account; Result = $(if ($passed) { "PASS" } else { "FAIL" }) }
}

try {
    $binary = Join-Path $work "wifi.test.exe"
    Copy-Item $Test $binary
    Read-Host "Settings > Privacy & security > Location: turn everything ON. Then press Enter"
    foreach ($account in "user", "system") {
        foreach ($step in "scan", "connect", "wrong-password", "while-joining") { Invoke-Step $step $account }
    }
    Read-Host "Location: turn the access for desktop apps OFF. Then press Enter"
    foreach ($account in "user", "system") { Invoke-Step "denied" $account }
    Read-Host "Location: turn it ON again. Then pull the adapter out and press Enter"
    foreach ($account in "user", "system") { Invoke-Step "pulled" $account }
} finally {
    $results | Format-Table -AutoSize | Out-String | Write-Host
    Stop-ScheduledTask $name -ErrorAction SilentlyContinue
    Unregister-ScheduledTask $name -Confirm:$false -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force $work
}

@"
This computer has left its Wi-Fi network: put the adapter back and join it again.

Then with Seed installed as a service, in the browser, once in English and once in Spanish:
  1. Wi-Fi page, location on:   the same access points and connection as above.
  2. Location off:              "Wi-Fi details hidden", with the way through Windows' Settings.
  3. Stop WLAN AutoConfig:      a scan says that this service is not running. Start it again.
  4. Settings > Network:        the adapter is listed under Wi-Fi, the network card under wired.
  5. Connect with a wrong password: the page shows Windows' reason, not a success.
"@ | Write-Host
