# Checks Seed's Wi-Fi on a Windows computer with a real adapter. CI's runners have
# none, so this is run by hand, in an elevated PowerShell:
#
#   $env:GOOS = "windows"; go test -c -o wifi.test.exe ./internal/wifi
#   .\scripts\windows-wifi-check.ps1 -Test .\wifi.test.exe -Adapter "Wi-Fi" -Ssid "a&b"
#
# Use a WPA2 test network, one with "&" in its name, that nothing else depends on:
# the check joins, leaves and forgets it. Every step runs as this user and as SYSTEM,
# which is the account of Seed's service. Expected: PASS for every line. Compare the
# access points and the connection with Windows' own Wi-Fi window.
param(
    [Parameter(Mandatory)] [string]$Test,
    [Parameter(Mandatory)] [string]$Adapter,
    [Parameter(Mandatory)] [string]$Ssid
)

$ErrorActionPreference = "Stop"
$Test = (Resolve-Path $Test).Path
$secure = Read-Host "Password of $Ssid" -AsSecureString
$password = [Net.NetworkCredential]::new("", $secure).Password
$work = New-Item -ItemType Directory -Force -Path (Join-Path $env:ProgramData "seed-wifi-check")
icacls $work /inheritance:r /grant "*S-1-5-18:(OI)(CI)F" "*S-1-5-32-544:(OI)(CI)F" | Out-Null
$results = @()

function Quote([string]$text) { "'" + $text.Replace("'", "''") + "'" }

function Invoke-Step([string]$step, [string]$account) {
    $out = Join-Path $work "$step-$account.txt"
    $run = Join-Path $work "run.ps1"
    @(
        "`$env:SEED_WIFI_STEP = $(Quote $step)"
        "`$env:SEED_WIFI_ADAPTER = $(Quote $Adapter)"
        "`$env:SEED_WIFI_SSID = $(Quote $Ssid)"
        "`$env:SEED_WIFI_PASSWORD = $(Quote $password)"
        "& $(Quote $Test) '-test.v' '-test.run' '^TestRealAdapter$' *> $(Quote $out)"
        "exit `$LASTEXITCODE"
    ) | Set-Content -Encoding utf8 $run
    $shell = (Get-Process -Id $PID).Path
    $arguments = "-NoProfile -ExecutionPolicy Bypass -File `"$run`""
    if ($account -eq "user") {
        $code = (Start-Process $shell $arguments -Wait -PassThru -NoNewWindow).ExitCode
    } else {
        $task = "seed-wifi-check"
        $action = New-ScheduledTaskAction -Execute $shell -Argument $arguments
        Register-ScheduledTask $task -Action $action -User "SYSTEM" -RunLevel Highest -Force | Out-Null
        Start-ScheduledTask $task
        do { Start-Sleep 1 } while ((Get-ScheduledTask $task).State -ne "Ready")
        $code = (Get-ScheduledTaskInfo $task).LastTaskResult
        Unregister-ScheduledTask $task -Confirm:$false
    }
    Remove-Item $run
    Get-Content $out | Write-Host
    $script:results += [pscustomobject]@{ Step = $step; Account = $account; Result = $(if ($code) { "FAIL" } else { "PASS" }) }
}

try {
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
    Remove-Item -Recurse -Force $work
}

@"
Then with Seed installed as a service, in the browser, once in English and once in Spanish:
  1. Wi-Fi page, location on:   the same access points and connection as above.
  2. Location off:              "Wi-Fi details hidden", with the way through Windows' Settings.
  3. Stop WLAN AutoConfig:      a scan says that this service is not running. Start it again.
  4. Settings > Network:        the adapter is listed under Wi-Fi, the network card under wired.
  5. Connect with a wrong password: the page shows Windows' reason, not a success.
"@ | Write-Host
