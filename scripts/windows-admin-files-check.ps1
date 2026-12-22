# Runs an administrator's commands from an elevated PowerShell and from Git Bash
# against the installed service (ci.yml), then starts the service, which refuses
# a data directory holding a file another account owns or can open.
param([Parameter(Mandatory)][string]$Msi)
$ErrorActionPreference = "Stop"
$name = "seed"
$exe = "$env:ProgramFiles\Seed\$name.exe"
$dir = Join-Path $env:ProgramData "Seed"
$service = "SeedNetworkDiagnostics"
$commands = @("setup --generate-password --updates off", "update --mode check")
$me = [Security.Principal.WindowsIdentity]::GetCurrent()
if ($me.IsSystem) { throw "this check proves nothing as SYSTEM" }

function Test-Files([string]$shell) {
    $sid = [Security.Principal.SecurityIdentifier]
    $refused = @(Get-ChildItem $dir -Recurse -Force | Where-Object {
        $acl = Get-Acl $_.FullName
        $acl.GetOwner($sid) -eq $me.User -or $acl.GetAccessRules($true, $true, $sid).IdentityReference -contains $me.User
    })
    & sc.exe start $service | Out-Null
    Start-Sleep -Seconds 5
    $state = (Get-Service $service).Status
    Write-Host "${shell}: service $state; files of the console's own account: $($refused.FullName -join ', ')"
    Stop-Service $service -ErrorAction SilentlyContinue
    return $refused.Count -eq 0 -and $state -eq "Running"
}

$ok = $true
foreach ($shell in "PowerShell", "Git Bash") {
    Start-Process msiexec.exe -Wait -ArgumentList "/i", "`"$Msi`"", "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0"
    Stop-Service $service
    foreach ($command in $commands) {
        # Setup prints the generated password once; it stays out of the log.
        if ($shell -eq "PowerShell") {
            & $exe @($command.Split(" ")) *> $null
        } else {
            & "$env:ProgramFiles\Git\bin\bash.exe" -c "`"`$PROGRAMFILES/Seed/$name.exe`" $command >/dev/null 2>&1"
        }
        if ($LASTEXITCODE -ne 0) { throw "${shell}: $name $command exited $LASTEXITCODE" }
    }
    $ok = (Test-Files $shell) -and $ok
    Start-Process msiexec.exe -Wait -ArgumentList "/x", "`"$Msi`"", "/qn", "/norestart", "PURGE=1"
}
if (-not $ok) { throw "the service would refuse files an administrator's command left" }
exit 0
