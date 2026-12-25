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

$ok = $true
foreach ($shell in "PowerShell", "Git Bash") {
    Start-Process msiexec.exe -Wait -ArgumentList "/i", "`"$Msi`"", "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0"
    Stop-Service $service
    foreach ($command in $commands) {
        if ($command.Contains("ADAPTER")) {
            # The interface the service chose at its start. Windows also lists
            # adapters that Seed does not.
            $adapter = (Get-Content "$data/exported.json" -Raw | ConvertFrom-Json).interface.default
            if (-not $adapter) { throw "${shell}: the exported configuration names no interface" }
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
    # What `seed backup` or a restore of 0.306 or 0.307 left. The package runs
    # `setup reset`, which repairs it also beside an archive anybody could have
    # changed: that one it refuses.
    $left = "$data/old-backup.tar.gz"
    $refused = "$data/changed-by-anybody.tar.gz"
    foreach ($file in $left, $refused) { [IO.File]::WriteAllText($file, "") }
    & icacls.exe $left.Replace("/", "\") /grant "$($me.Name):(F)" | Out-Null
    & icacls.exe $refused.Replace("/", "\") /grant "*S-1-5-32-545:(M)" | Out-Null
    & $exe setup reset *> $null
    if ($LASTEXITCODE -eq 0) { throw "${shell}: setup reset accepted $refused" }
    Remove-Item $refused
    $ok = (Test-Files "$shell, what an earlier release left") -and $ok
    # Going back to an older release: uninstall, with the data kept.
    Uninstall-Seed "PURGE=0"
    if (-not (Test-Path $backup)) { throw "the uninstall removed the data" }
    Start-Process msiexec.exe -Wait -ArgumentList "/i", "`"$Msi`"", "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0"
    Uninstall-Seed "PURGE=1"
}
if (-not $ok) { throw "the service would refuse files an administrator's command left" }
exit 0
