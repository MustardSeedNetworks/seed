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
    [ValidateSet("install", "data", "console", "backup", "secret", "iperf3", "license", "uninstall")]
    [string]$Stage
)

$ErrorActionPreference = "Stop"
$dataDir = Join-Path ([Environment]::GetFolderPath("CommonApplicationData")) "Seed"
$msi = Join-Path $env:GITHUB_WORKSPACE "dist\seed-windows-amd64.msi"
$newer = Join-Path $env:GITHUB_WORKSPACE "dist\seed-newer.msi"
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
        # An elevated console can back up and restore the stopped service, TLS
        # pair included, though only the service may read the key (D-SEED-216).
        # The second restore is the rebuilt host: the pair is gone.
        $archive = Join-Path $env:RUNNER_TEMP "seed-backup.tar.gz"
        $cert = Join-Path $dataDir "certs\server.crt"
        $key = Join-Path $dataDir "certs\server.key"
        function Test-KeyReadable {
            try { $null = [IO.File]::ReadAllBytes($key); $true } catch [UnauthorizedAccessException] { $false }
        }
        function Stop-Seed {
            Stop-Service SeedNetworkDiagnostics
            (Get-Service SeedNetworkDiagnostics).WaitForStatus("Stopped", "00:01:00")
        }
        Stop-Seed
        $before = (Get-FileHash $cert).Hash
        if (Test-KeyReadable) { throw "this console can read the TLS key, so the check proves nothing" }
        $null = Invoke-Bounded backup $seed "backup", "-o", "`"$archive`"" 60
        $entries = @(tar -tzf $archive)
        Write-Host "backup holds: $($entries -join ', ')"
        foreach ($want in "config/seed.json", "data/seed.db", "certs/server.crt", "certs/server.key") {
            if ($want -notin $entries) { throw "the backup has no $want" }
        }
        $allowed = "S-1-5-18", "S-1-5-32-544", [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        $others = (Get-Acl $archive).GetAccessRules($true, $true, [Security.Principal.SecurityIdentifier]).IdentityReference.Value |
            Where-Object { $_ -notin $allowed }
        if ($others) { throw "the backup is open to $others" }

        foreach ($case in "same host", "rebuilt host") {
            if ($case -eq "rebuilt host") {
                Stop-Seed
                # An administrator cannot delete the key itself, so the
                # directory goes.
                Move-Item (Join-Path $dataDir "certs") (Join-Path (Split-Path $dataDir) "Seed-old-certs")
            }
            $null = Invoke-Bounded restore $seed "restore", "--yes", "`"$archive`"" 60
            if (Test-KeyReadable) { throw "${case}: the restored TLS key opens for Administrators" }
            Start-Service SeedNetworkDiagnostics
            $status = $null
            foreach ($attempt in 1..30) {
                $status = Invoke-Bounded status-restored $seed "status", "--json" 30 @(0, 1, 2) | ConvertFrom-Json
                if ($status.running -and -not $status.error) { break }
                Start-Sleep -Seconds 2
            }
            if (-not $status.running -or $status.error) { throw "${case}: the service does not run on the restored state: $($status.error)" }
            if ((Get-FileHash $cert).Hash -ne $before) { throw "${case}: the service replaced the restored certificate" }
            Write-Host "${case}: the certificate survived the restore"
        }
    }
    "secret" {
        # Claims the service, saves a secret, restarts the service and has it
        # use the secret (seed#4384).
        $env:SEED_TEST_INSTALLED_SERVICE_SETUP_CODE = Join-Path $dataDir "data\setup\setup-code"
        $result = Invoke-Bounded secret (Join-Path $env:GITHUB_WORKSPACE "dist\seed.test.exe") "-test.v", "-test.run", "^TestInstalledServiceKeepsSecrets$" 120 @(0, 1)
        Write-Host $result
        if ($result -notmatch "--- PASS: TestInstalledServiceKeepsSecrets") { throw "a stored secret did not survive a restart of the service" }
    }
    "iperf3" {
        # The iperf3 server ends with the service that started it, whether the
        # service is stopped or killed. The stand-in is fakeiperf3; the service
        # finds it through a PATH of its own.
        $folder = New-Item -ItemType Directory -Force (Join-Path ([Environment]::GetFolderPath("CommonApplicationData")) "iperf3-check")
        Copy-Item (Join-Path $env:GITHUB_WORKSPACE "dist\iperf3.exe") $folder
        $key = "HKLM:\SYSTEM\CurrentControlSet\Services\SeedNetworkDiagnostics"
        $null = New-ItemProperty $key -Name Environment -PropertyType MultiString -Value "PATH=$folder;$env:SystemRoot\System32" -Force
        $env:SEED_TEST_INSTALLED_SERVICE_IPERF3 = Join-Path $env:RUNNER_TEMP "iperf3.pid"
        Restart-Service SeedNetworkDiagnostics
        foreach ($end in "stopped", "killed") {
            Start-Service SeedNetworkDiagnostics
            $result = Invoke-Bounded iperf3 (Join-Path $env:GITHUB_WORKSPACE "dist\seed.test.exe") "-test.v", "-test.run", "^TestInstalledServiceStartsIperf3$" 120 @(0, 1)
            Write-Host $result
            if ($result -notmatch "--- PASS: TestInstalledServiceStartsIperf3") { throw "the service started no iperf3 server" }
            $iperf3 = [int](Get-Content $env:SEED_TEST_INSTALLED_SERVICE_IPERF3)
            if ((Get-Process -Id $iperf3).Path -ne (Join-Path $folder "iperf3.exe")) { throw "process $iperf3 is not the stand-in" }
            if ($end -eq "stopped") {
                Stop-Service SeedNetworkDiagnostics
                (Get-Service SeedNetworkDiagnostics).WaitForStatus("Stopped", "00:01:00")
            } else {
                Stop-Process -Force -Id (Get-CimInstance Win32_Service -Filter "Name='SeedNetworkDiagnostics'").ProcessId
            }
            foreach ($attempt in 1..20) {
                $left = Get-Process -Id $iperf3 -ErrorAction SilentlyContinue
                if (-not $left) { break }
                Start-Sleep -Milliseconds 250
            }
            if ($left) { throw "iperf3 (process $iperf3) still runs after the service was $end" }
            Write-Host "service ${end}: iperf3 (process $iperf3) ended with it"
        }
        Remove-ItemProperty $key -Name Environment
        Start-Service SeedNetworkDiagnostics
    }
    "license" {
        # As scripts/test-package-license.sh does for the .deb: a removed trial
        # stays used through an update and an uninstall, and a license that
        # cannot be removed holds up neither the service nor the uninstall that
        # follows. It leaves the newer package installed.
        function Assert-TrialUsed([string]$when) {
            $null = Invoke-Bounded license-refused $seed "license", "trial" 60 @(1)
            $answer = Get-Content (Join-Path $logs "license-refused.err") -Raw
            if ($answer -notmatch "already had a license or a trial") { throw "${when}: refused for another reason: $answer" }
            Write-Host "${when}: no second trial"
        }
        # What the running service says, not only what the command reads.
        function Assert-ServiceEdition([string]$edition) {
            $env:SEED_TEST_INSTALLED_SERVICE_EDITION = $edition
            $result = Invoke-Bounded license-service (Join-Path $env:GITHUB_WORKSPACE "dist\seed.test.exe") "-test.v", "-test.run", "^TestInstalledServiceEdition$" 120 @(0, 1)
            Write-Host $result
            if ($result -notmatch "--- PASS: TestInstalledServiceEdition") { throw "the service does not run as $edition" }
        }
        $null = Invoke-Bounded license-trial $seed "license", "trial" 60
        # The administrator wrote the trial and the service opens it, so both
        # accounts read the same machine identity.
        Restart-Service SeedNetworkDiagnostics
        Assert-ServiceEdition "Trial"
        $null = Invoke-Bounded license-deactivate $seed "license", "deactivate" 60
        Assert-TrialUsed "trial removed"
        Invoke-Msiexec license-update "/i", "`"$newer`"", "/qn"
        $entry = Get-ItemProperty "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*" | Where-Object DisplayName -eq "Seed"
        if ($entry.DisplayVersion -ne "255.0.0") { throw "the package was not updated: $($entry.DisplayVersion)" }
        Assert-TrialUsed "updated"
        Invoke-Msiexec license-uninstall "/x", "`"$newer`"", "/qn"
        if (Test-Path -LiteralPath $seed) { throw "the program is still there after the uninstall" }
        Invoke-Msiexec license-install "/i", "`"$newer`"", "/qn"
        Assert-TrialUsed "removed and installed again"

        $file = Join-Path $dataDir "config\.license"
        Stop-Service SeedNetworkDiagnostics
        Remove-Item -LiteralPath $file -Force
        $null = New-Item -ItemType Directory $file
        $null = Invoke-Bounded license-damaged $seed "license", "deactivate" 60 @(1)
        Start-Service SeedNetworkDiagnostics
        Assert-ServiceEdition "Free"
    }
    "uninstall" {
        # What Seed keeps when a key is entered over a license a newer version saved.
        $null = New-Item -ItemType File (Join-Path $dataDir "config\.license.unread-x")
        Invoke-Msiexec uninstall "/x", "`"$newer`"", "/qn", "PURGE=1"
        if (Get-Service SeedNetworkDiagnostics -ErrorAction SilentlyContinue) { throw "service still registered after uninstall" }
        if (Test-Path -LiteralPath $dataDir) { throw "the purge left $dataDir" }
    }
}
