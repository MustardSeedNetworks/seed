# Runs an administrator's commands from an elevated PowerShell and from Git Bash
# against the installed service (ci.yml), then starts the service, which refuses
# a data directory holding a file another account owns or can open.
param([Parameter(Mandatory)][string]$Msi)
$ErrorActionPreference = "Stop"
$name = "seed"
$exe = "$env:ProgramFiles\Seed\$name.exe"
$dir = Join-Path $env:ProgramData "Seed"
$service = "SeedNetworkDiagnostics"
# In this order: a token needs the trial, a restore the backup. The archives go
# into Seed's own folder, where Seed keeps the copy an update makes.
$data = "$dir/data".Replace("\", "/") # Git Bash takes a backslash for an escape
$backup = "$data/by-hand.tar.gz"
$commands = @(
    "setup --generate-password --updates off", "update --mode check", "license trial",
    "token create --name check", "support-bundle -o $data/bundle.tar.gz", "backup -o $backup",
    "backup -o $($data.ToUpper())/other-case.tar.gz", "restore --yes $backup", "compact-database",
    "export-config -o $data/exported.json", "interface approve ADAPTER",
    "setup reset", "license deactivate", "reset-config --force"
)
$me = [Security.Principal.WindowsIdentity]::GetCurrent()
if ($me.IsSystem) { throw "this check proves nothing as SYSTEM" }

function Test-Files([string]$after) {
    $sid = [Security.Principal.SecurityIdentifier]
    $refused = @(Get-ChildItem $dir -Recurse -Force | Where-Object {
        $acl = Get-Acl $_.FullName
        $acl.GetOwner($sid) -eq $me.User -or $acl.GetAccessRules($true, $true, $sid).IdentityReference -contains $me.User
    })
    # The uninstaller asks this, and refuses on 3 and 4.
    & $exe update --unfinished *> $null
    $asked = $LASTEXITCODE
    & sc.exe start $service | Out-Null
    foreach ($i in 1..20) {
        Start-Sleep -Milliseconds 500
        if ((Get-Service $service).Status -in "Running", "Stopped") { break }
    }
    $state = (Get-Service $service).Status
    Stop-Service $service -ErrorAction SilentlyContinue
    Write-Host "${after}: service $state; update --unfinished $asked; files of the console's own account: $($refused.FullName -join ', ')"
    return $refused.Count -eq 0 -and $asked -eq 0 -and $state -eq "Running"
}

function Uninstall-Seed([string]$purge) {
    $removal = Start-Process msiexec.exe -Wait -PassThru -ArgumentList "/x", "`"$Msi`"", "/qn", "/norestart", $purge
    if ($removal.ExitCode -ne 0) { throw "the uninstall ended with $($removal.ExitCode)" }
}

# Settings asks this before it saves a request: is the update task there and enabled?
function Test-Updater([string]$expected) {
    $env:SEED_TEST_UPDATER = $expected
    & (Join-Path (Split-Path $Msi) "api.test.exe") "-test.v" "-test.run" '^TestTheUpdaterOnThisHost$' | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "$name does not find its update task $expected" }
}

# The listing of a folder can show an old time for a folder in it, so each is asked itself.
function Get-DataTree {
    (Get-ChildItem -LiteralPath $dir -Recurse -Force | Sort-Object FullName | ForEach-Object {
        "$($_.FullName) $($_.Length) $([IO.File]::GetLastWriteTimeUtc($_.FullName).Ticks) $((Get-Acl -LiteralPath $_.FullName).Sddl)"
    }) -join "`n"
}

function Test-Refused([string]$case, [string]$from, [string[]]$arguments) {
    $said = Join-Path $env:RUNNER_TEMP "by-hand.txt"
    $run = Start-Process $exe (@("serve") + $arguments) -PassThru -NoNewWindow -WorkingDirectory $from -RedirectStandardError $said
    $null = $run.Handle # or the exit code is lost
    if (-not $run.WaitForExit(30000)) { $run.Kill(); throw "${case}: $name serve runs beside the service" }
    $text = Get-Content -Raw $said
    if ($run.ExitCode -eq 0 -or $text -notlike "*belongs to the installed service $service*Start-Service $service*") {
        throw "${case}: exit $($run.ExitCode), $text"
    }
}

# Run by hand on the service's directories, Seed would leave files there that
# the service refuses. Without the service nothing stops it, so setup reset, which the
# MSI runs, repairs that and keeps the certificate. The service is stopped after it.
function Test-ByHand {
    $certs = Join-Path $dir "certs"
    $certificate = Join-Path $certs "server.crt"
    $own = Join-Path $env:RUNNER_TEMP "seed-own"
    New-Item -ItemType Directory $own | Out-Null
    $apart = @("--config", "$own\seed.json", "--cert-dir", "$own\certs")
    # The first start makes the certificate a moment after the service runs.
    foreach ($i in 1..60) { if (Test-Path $certificate) { break }; Start-Sleep -Milliseconds 500 }
    if (-not (Test-Path $certificate)) { throw "the installed service made no certificate" }
    Stop-Service $service
    $before = Get-DataTree
    Test-Refused "no settings" $own @()
    Test-Refused "started in the service's directory" $dir ($apart + @("--data-dir", "$own\data"))
    Test-Refused "the service's data directory" $own ($apart + @("--data-dir", "$dir\data"))
    $after = Get-DataTree
    if ($after -cne $before) { Compare-Object ($before -split "`n") ($after -split "`n") -CaseSensitive | Format-Table -Wrap | Out-Host; throw "a refused start changed $dir" }
    if (Get-ChildItem $own -Force) { throw "a refused start left files in $own" }

    $served = (Get-FileHash $certificate).Hash
    foreach ($path in $certs, $certificate) {
        & icacls.exe $path /grant "*$($me.User):F" | Out-Null
        if ($LASTEXITCODE -ne 0) { throw "icacls exited $LASTEXITCODE on $path" }
    }
    Start-Service $service -ErrorAction SilentlyContinue
    Start-Sleep -Seconds 5
    if ((Get-Service $service).Status -eq "Running") { throw "the service runs on a certificate that somebody else can change, so this proves nothing" }
    & $exe setup reset
    if ($LASTEXITCODE -ne 0) { throw "$name setup reset exited $LASTEXITCODE" }
    Start-Service $service
    Start-Sleep -Seconds 5
    if ((Get-Service $service).Status -ne "Running") { throw "the service did not start after setup reset" }
    if ((Get-FileHash $certificate).Hash -ne $served) { throw "the certificate was replaced" }
    Stop-Service $service
    Write-Host "Seed run by hand is refused, and setup reset repairs what one left."
}

$ok = $true
foreach ($shell in "PowerShell", "Git Bash") {
    Start-Process msiexec.exe -Wait -ArgumentList "/i", "`"$Msi`"", "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0"
    Stop-Service $service
    foreach ($command in $commands) {
        if ($command.Contains("ADAPTER")) {
            # The interface the service chose at its start. Windows also lists
            # adapters that Seed does not.
            $adapter = (Get-Content "$data/interface-in-use.json" -Raw | ConvertFrom-Json).interface
            if (-not $adapter) { throw "${shell}: the service noted no interface in use" }
        }
        if ($shell -eq "PowerShell") {
            $output = & $exe @($command.Split(" ").Replace("ADAPTER", $adapter)) 2>&1
        } else {
            $output = & "$env:ProgramFiles\Git\bin\bash.exe" -c "`"`$PROGRAMFILES/Seed/$name.exe`" $($command.Replace("ADAPTER", "'$adapter'")) 2>&1"
        }
        if ($LASTEXITCODE -ne 0) {
            # These two print a password or a token, which stays out of the log.
            if ($command -notmatch "^(setup --generate-password|token create) ") { $output | Out-Host }
            throw "${shell}: $name $command exited $LASTEXITCODE"
        }
        $ok = (Test-Files "$shell, $name $command") -and $ok
    }
    # A backup in another folder is open to the administrator who made it, and stays so
    # when it is moved here. The package runs `setup reset`, which repairs it also
    # beside an archive anybody could have changed: that one it refuses.
    $made = "$env:USERPROFILE/moved.tar.gz"
    $moved = "$data/moved.tar.gz"
    $refused = "$data/changed-by-anybody.tar.gz"
    & $exe backup -o $made | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "${shell}: the backup to move exited $LASTEXITCODE" }
    Move-Item $made $moved
    if ((Get-Acl $moved).GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier]).IdentityReference -notcontains $me.User) {
        throw "${shell}: $moved is not open to this account, so this proves nothing"
    }
    [IO.File]::WriteAllText($refused, "")
    & icacls.exe $refused.Replace("/", "\") /grant "*S-1-5-32-545:(M)" | Out-Null
    & $exe setup reset *> $null
    if ($LASTEXITCODE -eq 0) { throw "${shell}: setup reset accepted $refused" }
    Remove-Item $refused
    $ok = (Test-Files "$shell, a backup moved here") -and $ok
    # Going back to an older release: uninstall, with the data kept.
    Uninstall-Seed "PURGE=0"
    if (-not (Test-Path $backup)) { throw "the uninstall removed the data" }
    Start-Process msiexec.exe -Wait -ArgumentList "/i", "`"$Msi`"", "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0"
    Uninstall-Seed "PURGE=1"
}
# On an install of its own. The purge before it can leave files that a service
# which had just started still made, and a new install does not start on those.
if (Test-Path $dir) { Remove-Item $dir -Recurse -Force }
Test-Updater "missing"
Start-Process msiexec.exe -Wait -ArgumentList "/i", "`"$Msi`"", "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0"
Test-Updater "ready"
Test-ByHand
Uninstall-Seed "PURGE=1"
if (-not $ok) { throw "the service would refuse files an administrator's command left" }
exit 0
