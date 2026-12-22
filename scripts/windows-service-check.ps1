# Checks the installed Windows service keeps its data under ProgramData and
# that an elevated console reads the service's tree (ci.yml, Windows Service).
#
# Each stage is its own workflow step, so when a run hangs the jobs API names
# the stage even if the runner uploads no log (G-72). Every external call is
# bounded here: msiexec and seed.exe run with their output in files, not on the
# runner's pipe, and a call that overruns is killed and fails with its process
# tree printed.
param(
    [Parameter(Mandatory)]
    [ValidateSet("install", "data", "console", "backup", "secret", "uninstall")]
    [string]$Stage
)

$ErrorActionPreference = "Stop"
$dataDir = Join-Path ([Environment]::GetFolderPath("CommonApplicationData")) "Seed"
$msi = Join-Path $env:GITHUB_WORKSPACE "dist\seed-windows-amd64.msi"
$seed = "$env:ProgramFiles\Seed\seed.exe"
# Diagnostics prints everything in here.
$logs = New-Item -ItemType Directory -Force -Path (Join-Path $env:RUNNER_TEMP "msi-logs")

function Show-ProcessTree([int]$rootId) {
    $all = Get-CimInstance Win32_Process
    $ids = @($rootId)
    for ($i = 0; $i -lt $ids.Count; $i++) {
        $ids += @($all | Where-Object { $_.ParentProcessId -eq $ids[$i] } | ForEach-Object { $_.ProcessId })
    }
    $all | Where-Object { $_.ProcessId -in $ids } |
        Format-Table ProcessId, ParentProcessId, Name, CommandLine -AutoSize | Out-String -Width 300 | Write-Host
}

# Runs $file with output to files under $logs and returns its stdout. Throws
# on a timeout or an exit code outside $okCodes.
function Invoke-Bounded([string]$name, [string]$file, [string[]]$arguments, [int]$seconds, [int[]]$okCodes = @(0)) {
    $out = Join-Path $logs "$name.out"
    $err = Join-Path $logs "$name.err"
    Write-Host "$(Get-Date -Format o) $name"
    $p = Start-Process $file -ArgumentList $arguments -NoNewWindow -PassThru -RedirectStandardOutput $out -RedirectStandardError $err
    $null = $p.Handle # keeps ExitCode readable after the process exits
    if (-not $p.WaitForExit($seconds * 1000)) {
        Show-ProcessTree $p.Id
        Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
        Get-Content $err -ErrorAction SilentlyContinue | Write-Host
        throw "$name did not finish within $seconds s"
    }
    if ($p.ExitCode -notin $okCodes) {
        Get-Content $err -ErrorAction SilentlyContinue | Write-Host
        throw "$name exited $($p.ExitCode)"
    }
    Get-Content $out -Raw
}

# /norestart: a test must never let msiexec restart the machine it runs on. Exit
# code 3010 (restart needed) fails: the MSI must stop whatever holds its files.
function Invoke-Msiexec([string]$name, [string[]]$arguments) {
    $log = Join-Path $logs "service-data-$name.log"
    $null = Invoke-Bounded "msiexec-$name" msiexec.exe ($arguments + "/norestart", "/l*v", "`"$log`"") 300
}

switch ($Stage) {
    "install" {
        Invoke-Msiexec install "/i", "`"$msi`"", "/qn"
        $deadline = (Get-Date).AddSeconds(90)
        $version = $null
        while ($null -eq $version) {
            try {
                $version = Invoke-RestMethod -Uri "https://localhost:8443/__version" -TimeoutSec 5
            } catch {
                if ((Get-Date) -gt $deadline) { throw "no answer from /__version within 90s: $_" }
                Start-Sleep -Seconds 2
            }
        }
        $version | ConvertTo-Json | Write-Host
        if ($version.version -ne $env:EXPECTED_VERSION) { throw "version is $($version.version), expected $env:EXPECTED_VERSION" }
        if ([string]::IsNullOrEmpty($version.uiBuildHash) -or $version.uiBuildHash -eq "unknown") { throw "uiBuildHash is empty: the UI was not embedded" }
    }
    "data" {
        foreach ($file in "config\seed.json", "config\credential.key", "data\seed.db", "logs\seed.log", "certs\server.crt", "certs\server.key", "data\setup\setup-code") {
            if (-not (Test-Path -LiteralPath (Join-Path $dataDir $file))) { throw "missing $dataDir\$file" }
        }
        # What the audit found: cwd-relative paths landing in System32, and
        # the config in the service account's profile.
        $system32 = Join-Path $env:SystemRoot "System32"
        $profile = Join-Path $system32 "config\systemprofile"
        foreach ($stray in "$system32\data", "$system32\logs", "$system32\certs", "$profile\.config\seed", "$profile\.local\share\seed") {
            if (Test-Path -LiteralPath $stray) { throw "service wrote outside ProgramData: $stray" }
        }
    }
    "console" {
        # An elevated console must read the service's config, not the user
        # profile's (which does not exist here, so a wrong path cannot pass).
        $validation = Invoke-Bounded validate-config $seed "validate-config", "--json" 60 | ConvertFrom-Json
        if ($validation.path -ne (Join-Path $dataDir "config\seed.json")) { throw "validate-config read $($validation.path), not the service config" }
        $exported = Invoke-Bounded export-config $seed "export-config" 60 | ConvertFrom-Json
        if ($exported.server.port -ne 8443) { throw "export-config sees port $($exported.server.port), not the service's 8443" }
        # status reads the single-instance lock the service holds and asks it
        # for /__version, so this fails if the service took no lock or the
        # console looked in the wrong tree.
        $status = Invoke-Bounded status $seed "status", "--json" 60 | ConvertFrom-Json
        if (-not $status.running) { throw "status reports the service not running" }
        if ($status.port -ne 8443) { throw "status sees port $($status.port), not 8443" }
        if ($status.version -ne $env:EXPECTED_VERSION) { throw "status sees version $($status.version), expected $env:EXPECTED_VERSION" }
    }
    "backup" {
        # An elevated console can back up and restore the stopped service, and
        # the SYSTEM-only TLS key is left out (seed#3871).
        $archive = Join-Path $env:RUNNER_TEMP "seed-backup.tar.gz"
        Stop-Service SeedNetworkDiagnostics
        (Get-Service SeedNetworkDiagnostics).WaitForStatus("Stopped", "00:01:00")
        $null = Invoke-Bounded backup $seed "backup", "-o", "`"$archive`"" 60
        $entries = @(tar -tzf $archive)
        Write-Host "backup holds: $($entries -join ', ')"
        foreach ($want in "config/seed.json", "data/seed.db") {
            if ($want -notin $entries) { throw "the backup has no $want" }
        }
        if ($entries -match "server\.(key|crt)") { throw "the backup carries the TLS pair" }
        $null = Invoke-Bounded restore $seed "restore", "--yes", "`"$archive`"" 60
        Start-Service SeedNetworkDiagnostics
        $status = $null
        foreach ($attempt in 1..30) {
            $status = Invoke-Bounded status-restored $seed "status", "--json" 30 @(0, 1, 2) | ConvertFrom-Json
            if ($status.running -and -not $status.error) { break }
            Start-Sleep -Seconds 2
        }
        if (-not $status.running -or $status.error) { throw "the service does not run on the restored state: $($status.error)" }
    }
    "secret" {
        # Claims the service, saves a secret, restarts the service and has it
        # use the secret (seed#4384).
        $env:SEED_TEST_INSTALLED_SERVICE_SETUP_CODE = Join-Path $dataDir "data\setup\setup-code"
        $result = Invoke-Bounded secret go "test", "-count=1", "-v", "-run", "^TestInstalledServiceKeepsSecrets$", "./cmd/seed" 420 @(0, 1)
        Write-Host $result
        if ($result -notmatch "--- PASS: TestInstalledServiceKeepsSecrets") { throw "a stored secret did not survive a restart of the service" }
    }
    "uninstall" {
        Invoke-Msiexec uninstall "/x", "`"$msi`"", "/qn", "PURGE=1"
        if (Get-Service SeedNetworkDiagnostics -ErrorAction SilentlyContinue) { throw "service still registered after uninstall" }
    }
}
