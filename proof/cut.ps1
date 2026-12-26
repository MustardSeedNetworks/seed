# Cuts an upgrade off again and again, and says what the later uninstall leaves behind.
# For a throwaway runner only: it kills installers.
param([Parameter(Mandatory)][string]$Older, [Parameter(Mandatory)][string]$Newer,
    [int]$AsTheTest = 0, [int]$Spread = 0, [int]$Aimed = 0, [int]$AimedTries = 25, [int]$TwoRules = 0)
$ErrorActionPreference = 'Stop'
$Older = (Resolve-Path $Older).Path; $Newer = (Resolve-Path $Newer).Path
$logs = "$env:RUNNER_TEMP\cut-logs"; $null = New-Item -ItemType Directory -Force $logs
$installDir = "$env:ProgramFiles\Seed"; $dataDir = "$env:ProgramData\Seed"
$uninstall = 'SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall'
$components = 'SOFTWARE\Microsoft\Windows\CurrentVersion\Installer\UserData\S-1-5-18\Components'
Add-Type -TypeDefinition @'
using System; using System.Collections.Generic; using System.Runtime.InteropServices; using System.Text;
public static class Msi {
  [DllImport("msi.dll", CharSet = CharSet.Unicode)] static extern uint MsiEnumClientsW(string component, uint index, StringBuilder product);
  [DllImport("msi.dll", CharSet = CharSet.Unicode)] public static extern int MsiQueryProductStateW(string product);
  [DllImport("advapi32.dll", CharSet = CharSet.Unicode)] static extern int RegOpenKeyExW(IntPtr root, string path, uint options, uint access, out IntPtr key);
  [DllImport("advapi32.dll", CharSet = CharSet.Unicode)] static extern int RegQueryValueExW(IntPtr key, string name, IntPtr reserved, IntPtr type, IntPtr data, IntPtr size);
  [DllImport("advapi32.dll")] static extern int RegCloseKey(IntPtr key);
  [DllImport("kernel32.dll", SetLastError = true)] static extern IntPtr OpenProcess(uint access, bool inherit, int pid);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool TerminateProcess(IntPtr process, uint code);
  [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr handle);
  static readonly IntPtr Machine = new IntPtr(unchecked((int)0x80000002));
  public static List<string> Clients(string component) { var all = new List<string>(); var p = new StringBuilder(39);
    for (uint i = 0; MsiEnumClientsW(component, i, p) == 0; i++) all.Add(p.ToString()); return all; }
  public static bool Exists(string path, string value) { IntPtr key;
    if (RegOpenKeyExW(Machine, path, 0, 0x20119, out key) != 0) return false;
    try { return string.IsNullOrEmpty(value) || RegQueryValueExW(key, value, IntPtr.Zero, IntPtr.Zero, IntPtr.Zero, IntPtr.Zero) == 0; } finally { RegCloseKey(key); } }
  // Ends the process as soon as the value is gone, or that many milliseconds later.
  public static bool Cut(int pid, string path, string value, int delay, int timeout) {
    var process = OpenProcess(1, false, pid); if (process == IntPtr.Zero) throw new Exception("OpenProcess: " + Marshal.GetLastWin32Error());
    try { var end = Environment.TickCount64 + timeout;
      while (Exists(path, value)) if (Environment.TickCount64 > end) return false;
      if (delay > 0) System.Threading.Thread.Sleep(delay);
      return TerminateProcess(process, 1); } finally { CloseHandle(process); } }
}
'@
function Read-Rows([string]$msi, [string]$query, [int]$columns) {
    $installer = New-Object -ComObject WindowsInstaller.Installer; $database = $installer.OpenDatabase($msi, 0)
    $view = $database.OpenView($query); $null = $view.Execute()
    while ($record = $view.Fetch()) {
        , @(1..$columns | ForEach-Object { $record.GetType().InvokeMember('StringData', 'GetProperty', $null, $record, $_) })
        $null = [Runtime.InteropServices.Marshal]::FinalReleaseComObject($record)
    }
    $null = $view.Close()
    foreach ($object in $view, $database, $installer) { $null = [Runtime.InteropServices.Marshal]::FinalReleaseComObject($object) }
}
function Get-Code([string]$msi) { @(Read-Rows $msi "SELECT ``Value`` FROM ``Property`` WHERE ``Property`` = 'ProductCode'" 1)[0][0] }
$olderCode = Get-Code $Older; $newerCode = Get-Code $Newer
$name = @{}; $olderIds = [ordered]@{}
foreach ($row in Read-Rows $Newer 'SELECT `Component`, `ComponentId` FROM `Component`' 2) { if ($row[1]) { $name[$row[1]] = $row[0] } }
foreach ($row in Read-Rows $Older 'SELECT `Component`, `ComponentId` FROM `Component`' 2) { if ($row[1]) { $name[$row[1]] = $row[0]; $olderIds[$row[0]] = $row[1] } }
function Get-Name([string]$id) { if ($name[$id]) { $name[$id] } else { $id } }
Write-Host "older $olderCode, newer $newerCode, sizes $((Get-Item $Older).Length) and $((Get-Item $Newer).Length)"
Write-Host "components of the older: $(($olderIds.GetEnumerator() | ForEach-Object { "$($_.Key)=$($_.Value)" }) -join ' ')"
# How Windows Installer writes a GUID in the names of its keys.
function Get-Packed([string]$guid) {
    $d = $guid.Trim('{}').Split('-')
    $out = foreach ($part in $d[0..2]) { $c = $part.ToCharArray(); [array]::Reverse($c); -join $c }
    $rest = $d[3] + $d[4]
    (-join $out) + (-join (0..7 | ForEach-Object { "$($rest[2 * $_ + 1])$($rest[2 * $_])" }))
}
$olderPacked = Get-Packed $olderCode

function Get-Entries {
    @(Get-ItemProperty 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\*' -ErrorAction SilentlyContinue |
        Where-Object { $_.DisplayName -eq 'Seed' } | ForEach-Object DisplayVersion | Sort-Object)
}
# The parts that the older version still claims, although Windows does not know it any more.
function Get-Orphans {
    if ([Msi]::MsiQueryProductStateW($olderCode) -eq 5) { return @() }
    @($olderIds.GetEnumerator() | Where-Object { [Msi]::Clients($_.Value) -contains $olderCode } | ForEach-Object Key)
}
function Get-Roots { @(Get-ChildItem Cert:\LocalMachine\Root | ForEach-Object Thumbprint) }
$rootsBefore = Get-Roots
function Get-Left {
    @(
        if (Get-Service SeedNetworkDiagnostics -ErrorAction SilentlyContinue) { 'service' }
        if (Test-Path $installDir) { 'program folder' }
        if (Get-ScheduledTask -TaskName 'Seed Update*' -ErrorAction SilentlyContinue) { 'tasks' }
        if (Get-NetFirewallRule -DisplayName 'Seed web interface' -ErrorAction SilentlyContinue) { 'firewall' }
        if (Test-Path "$([Environment]::GetFolderPath('CommonPrograms'))\Seed.lnk") { 'start menu' }
        if (Test-Path HKLM:\SYSTEM\CurrentControlSet\Services\EventLog\Application\SeedNetworkDiagnostics) { 'event source' }
        if ([Environment]::GetEnvironmentVariable('Path', 'Machine') -like '*\Seed\*') { 'path' }
        if (Get-Roots | Where-Object { $_ -notin $rootsBefore }) { 'certificate' }
        if (Test-Path $dataDir) { 'data' }
    )
}
# Two rules can have the same name, and removing by name may take only one.
function Get-Rules { @(Get-NetFirewallRule -DisplayName 'Seed web interface' -ErrorAction SilentlyContinue | ForEach-Object { $_.Name.Substring(0, 9) + '}' }) }
function Invoke-Msi([string]$log, [string[]]$arguments) {
    $p = Start-Process msiexec.exe -Wait -PassThru -ArgumentList ($arguments + '/qn', '/norestart', '/l*vx', "`"$logs\$log.log`"")
    if ($p.ExitCode -ne 0) { Write-Host "    $log ended with $($p.ExitCode)" }
}
function Clear-All([string]$log) {
    Invoke-Msi "$log-clear-older" '/i', "`"$Older`""
    Invoke-Msi "$log-clear-newer" '/i', "`"$Newer`""
    foreach ($code in $newerCode, $olderCode) { if ([Msi]::MsiQueryProductStateW($code) -eq 5) { Invoke-Msi "$log-clear-$(if ($code -eq $newerCode) { 'purge' } else { 'purge-older' })" '/x', $code, 'PURGE=1' } }
    $left = Get-Left
    if ($left -or (Get-Entries)) { throw "cannot get back to a clean machine: $($left -join ', ')" }
}
if (Get-Left) { throw "not a clean machine: $((Get-Left) -join ', ')" }

# Uncut upgrades first: the order of the parts, and the time between them.
$order = @()
foreach ($n in 1..3) {
    Invoke-Msi "whole-$n-older" '/i', "`"$Older`""
    Invoke-Msi "whole-$n-upgrade" '/i', "`"$Newer`""
    $steps = @(Select-String -LiteralPath "$logs\whole-$n-upgrade.log" -Pattern '\[(\d\d:\d\d:\d\d:\d{3})\]: Executing op: (ProductUnregister|ComponentUnregister\(ComponentId=(\{[0-9A-F-]+\})|ActionStart\(Name=(StopServices|RemoveFiles|RemoveRegistryValues))' |
        ForEach-Object { $g = $_.Matches[0].Groups; [pscustomobject]@{ at = $g[1].Value; id = $g[3].Value; what = if ($g[3].Value) { Get-Name $g[3].Value } elseif ($g[4].Value) { $g[4].Value } else { 'off the record' } } })
    Write-Host "whole upgrade ${n}: $(($steps | Select-Object -First 14 | ForEach-Object { "$($_.at) $($_.what)" }) -join ' | ')"
    if (-not $order) { $order = @($steps | Where-Object id | ForEach-Object id) }
    Invoke-Msi "whole-$n-purge" '/x', "`"$Newer`"", 'PURGE=1'
    if (Get-Left) { throw "an uncut upgrade already leaves $((Get-Left) -join ', ')" }
}
$fw = [array]::IndexOf($order, $olderIds['Firewall'])
if ($fw -lt 0) { throw 'the log does not name the firewall part' }
Write-Host "order: $(($order | ForEach-Object { Get-Name $_ }) -join ', ')"

# A second rule of the same name, added through the interface that the installer uses.
for ($n = 1; $n -le $TwoRules; $n++) {
    Invoke-Msi "two-rules-$n-install" '/i', "`"$Newer`""
    $policy = New-Object -ComObject HNetCfg.FwPolicy2
    $have = @($policy.Rules | Where-Object { $_.Name -eq 'Seed web interface' })
    Write-Host "two rules ${n}: the installer wrote $($have.Count): program '$($have[0].ApplicationName)' ports '$($have[0].LocalPorts)' profiles $($have[0].Profiles) group '$($have[0].Grouping)' description '$($have[0].Description)'"
    $rule = New-Object -ComObject HNetCfg.FWRule
    $rule.Name = $have[0].Name; $rule.Protocol = $have[0].Protocol; $rule.LocalPorts = $have[0].LocalPorts
    $rule.Direction = $have[0].Direction; $rule.Profiles = $have[0].Profiles; $rule.Action = $have[0].Action; $rule.Enabled = $true
    $policy.Rules.Add($rule)
    $with = @(Get-Rules)
    Invoke-Msi "two-rules-$n-purge" '/x', "`"$Newer`"", 'PURGE=1'
    $after = @(Get-Rules)
    Write-Host "RESULT two rules ${n}: $($with.Count) before the uninstall [$($with -join ' ')], $($after.Count) after it [$($after -join ' ')], left [$((Get-Left) -join ', ')]"
    Get-NetFirewallRule -DisplayName 'Seed web interface' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
    if (Get-Left) { Clear-All "two-rules-$n" }
}

$results = [Collections.Generic.List[object]]::new()
function Invoke-Cut([string]$mode, [int]$i) {
    $tag = "$mode-$i"
    Invoke-Msi "$tag-older" '/i', "`"$Older`""
    $trigger = ''
    if ($mode -eq 'as-the-test') {
        # As smoke.ps1 of 2.0.0 does it, without a log of the upgrade, as there.
        $upgrade = Start-Process msiexec.exe -ArgumentList @('/i', "`"$Newer`"", '/qn') -PassThru
        while ((Get-Entries) -and -not $upgrade.HasExited) { Start-Sleep -Milliseconds 10 }
    } else {
        $path = "$uninstall\$olderCode"; $value = $null; $delay = 0; $trigger = 'off the record'
        if ($mode -eq 'spread') { $delay = [int](($i - 1) * 1300 / [Math]::Max(1, $Spread - 1)); $trigger += " +$delay ms" }
        else {
            # In turn, one and two parts before the firewall's.
            for ($k = $fw - 1 - (($i - 1) % 2); $k -ge 0; $k--) {
                $key = "$components\$(Get-Packed $order[$k])"
                if ([Msi]::Exists($key, $olderPacked)) { $path = $key; $value = $olderPacked; $trigger = "$(Get-Name $order[$k]) given up"; break }
            }
        }
        if (-not [Msi]::Exists($path, $value)) { throw "nothing to wait for at $path" }
        $server = (Get-CimInstance Win32_Service -Filter "Name='msiserver'").ProcessId
        if (-not $server) { Start-Service msiserver; $server = (Get-CimInstance Win32_Service -Filter "Name='msiserver'").ProcessId }
        $null = Start-Process msiexec.exe -PassThru -ArgumentList '/i', "`"$Newer`"", '/qn', '/l*vx', "`"$logs\$tag-cut.log`""
        if (-not [Msi]::Cut($server, $path, $value, $delay, 60000)) { Write-Host "    ${tag}: the process was gone already, or never got there" }
    }
    Get-Process msiexec -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Get-Process msiexec -ErrorAction SilentlyContinue | Wait-Process -Timeout 30 -ErrorAction SilentlyContinue
    (Get-Service msiserver).WaitForStatus('Stopped', [TimeSpan]::FromSeconds(30))
    $entries = Get-Entries
    if ($entries) { Write-Host "${tag}: not cut between the two, on record: $($entries -join ', ')"; Clear-All $tag; return }
    $orphans = @(Get-Orphans); $rulesCut = @(Get-Rules)
    Invoke-Msi "$tag-by-hand" '/i', "`"$Newer`""
    $listed = (Get-Entries) -join ' and '; $still = @(Get-Orphans); $rulesHand = @(Get-Rules)
    Invoke-Msi "$tag-purge" '/x', "`"$Newer`"", 'PURGE=1'
    $left = @(Get-Left); $after = (Get-Entries) -join ' and '
    $refused = @(Select-String -LiteralPath "$logs\$tag-purge.log" -Pattern 'Disallowing uninstallation of component: (\{[0-9A-F-]+\})' | ForEach-Object { Get-Name $_.Matches[0].Groups[1].Value })
    Write-Host "${tag} ($trigger): claims after the cut [$($orphans -join ', ')], after the same installer [$($still -join ', ')], on record then '$listed'; the uninstall refused [$($refused -join ', ')], left [$($left -join ', ')], on record '$after'; rules after the cut [$($rulesCut -join ' ')], after the same installer [$($rulesHand -join ' ')], after the uninstall [$(@(Get-Rules) -join ' ')]"
    $results.Add([pscustomobject]@{ mode = $mode; i = $i; trigger = $trigger; claims = $orphans -join ', '; rulesCut = $rulesCut.Count; rulesHand = $rulesHand.Count; claimsLater = $still -join ', '; listed = $listed; refused = $refused -join ', '; left = $left -join ', '; listedAfter = $after })
    if ($left -or $after) { Clear-All $tag }
}
try {
    if ($AsTheTest) { foreach ($i in 1..$AsTheTest) { Invoke-Cut 'as-the-test' $i } }
    if ($Spread) { foreach ($i in 1..$Spread) { Invoke-Cut 'spread' $i } }
    if ($Aimed) {
        # Until so many cuts left the firewall's claim but not the first part's.
        $first = Get-Name $order[0]
        for ($i = 1; $i -le $AimedTries; $i++) {
            Invoke-Cut 'aimed' $i
            $hits = @($results | Where-Object { $_.mode -eq 'aimed' -and ($_.claims -split ', ') -contains 'Firewall' -and ($_.claims -split ', ') -notcontains $first }).Count
            if ($hits -ge $Aimed) { break }
        }
        Write-Host "aimed: $hits cuts hit the moment before the firewall part"
    }
} finally {
    $results | Export-Csv "$logs\results.csv" -NoTypeInformation
    foreach ($group in $results | Group-Object mode) {
        $bad = @($group.Group | Where-Object { $_.left -or $_.listedAfter })
        Write-Host "RESULT $($group.Name): $($group.Count) cuts, $($bad.Count) with leftovers"
        $group.Group | Group-Object claims, refused, left, listed, rulesCut, rulesHand | Sort-Object Count -Descending | ForEach-Object {
            $r = $_.Group[0]; Write-Host "  $($_.Count) x claims [$($r.claims)] refused [$($r.refused)] left [$($r.left)] on record before the uninstall '$($r.listed)' rules after the cut $($r.rulesCut), after the same installer $($r.rulesHand)"
        }
    }
}
