"""One step of the acceptance run, as root in the machine. Seed is used as its page uses it.

A wrong check is noted and the step goes on; its exit is 3 then. Exit 2 is a machine that the
next steps can't use either: no installation, no answer, no sign-in."""
import glob, hashlib, http.cookiejar, json, os, re, sqlite3, ssl, subprocess, sys, time, traceback, urllib.error, urllib.request

MAC = "52:54:00:77:00:01"
DHCP = "10.77.0.100/24"
PASSWORD = open("/root/password").read().strip()
BEFORE = "/root/before.json"
ASLEEP = "/root/asleep.json"
UBUNTU = os.path.exists("/usr/bin/apt-get")
os.environ["DEBIAN_FRONTEND"] = "noninteractive"
FOLDERS = ("/run/systemd/network", "/etc/systemd/network", "/run/NetworkManager/system-connections",
           "/etc/NetworkManager/system-connections")


wrong = []


class Unusable(Exception):
    """Nothing after this makes sense."""


def note(what):
    wrong.append(what)
    print(f"WRONG {what}", flush=True)


def out(*cmd, ok=True):
    done = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    if ok and done.returncode:
        # The package prints a link with the one-time setup code.
        said = "\n".join(l for l in done.stdout.splitlines() if "://" not in l)
        raise RuntimeError(f"{' '.join(cmd)}: {done.returncode}\n{said[-3000:]}")
    return done.stdout.strip()


def check(what, good, seen=""):
    if good:
        print(f"ok    {what}", flush=True)
    else:
        note(f"{what}: {seen}")


NAME = next(l["ifname"] for l in json.loads(out("ip", "-j", "link")) if l.get("address") == MAC)


def addresses():
    links = json.loads(out("ip", "-j", "-4", "addr", "show", "dev", NAME))
    return [f"{a['local']}/{a['prefixlen']}" for l in links for a in l.get("addr_info", [])]


def want(what, address, within=60):
    end = time.monotonic() + within
    while addresses() != [address] and time.monotonic() < end:
        time.sleep(0.5)
    time.sleep(2)
    check(f"{what}: {address}", addresses() == [address], addresses())


def files():
    """What Seed wrote for the interface."""
    return sorted(p for d in FOLDERS for p in glob.glob(d + "/**/*seed*", recursive=True))


class Seed:
    def __init__(self):
        tls = ssl.create_default_context()
        tls.check_hostname, tls.verify_mode = False, ssl.CERT_NONE
        self.web = urllib.request.build_opener(urllib.request.HTTPSHandler(context=tls),
                                               urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        end = time.monotonic() + 90
        while True:
            try:
                self.setup = self.ask("GET", "/setup/status")
                break
            except (urllib.error.URLError, ConnectionError) as e:
                if time.monotonic() > end:
                    raise Unusable(f"Seed does not answer: {e}")
                time.sleep(1)

    def ask(self, method, path, body=None, headers=None):
        data = None if body is None else json.dumps(body).encode()
        req = urllib.request.Request("https://127.0.0.1:8443/api/v1" + path, data, method=method,
                                     headers={"Content-Type": "application/json", **(headers or {})})
        try:
            with self.web.open(req, timeout=150) as answer:
                return json.loads(answer.read() or b"{}")
        except urllib.error.HTTPError as e:
            raise RuntimeError(f"{method} {path}: {e.code} {e.read().decode()[:1500]}") from e

    def sign_in(self):
        try:
            self.ask("POST", "/auth/login", {"username": "accept", "password": PASSWORD})
        except RuntimeError as e:
            raise Unusable(f"no sign-in: {e}") from e
        return self

    def csrf(self):
        return {"X-CSRF-Token": self.ask("GET", "/auth/csrf")["token"]}

    def change(self, method, path, body):
        """A refusal is noted, and what follows shows what the machine has."""
        try:
            csrf = self.csrf()
            token = self.ask("POST", "/auth/step-up", {"password": PASSWORD}, csrf)["token"]
            self.ask(method, "/telemetry/ipconfig/settings" + path, body, {**csrf, "X-Seed-Step-Up": token})
        except RuntimeError as e:
            note(e)

    def selected(self):
        return self.ask("GET", "/interface")["interface"]

    def select(self):
        """As the page does. A start of the service forgets it, in the last release too."""
        self.ask("PUT", "/interface", {"interface": NAME}, self.csrf())
        now = self.selected()
        check(f"{NAME} is selected in Seed", now == NAME, now)
        return self

    def settings(self):
        """Those of the selected interface; the page has no others."""
        now = self.ask("GET", "/telemetry/ipconfig/settings")
        check(f"the page's settings are those of {NAME}", now["interface"] == NAME, now)
        return now

    def shows_dhcp(self):
        now = self.settings()
        check("the page shows DHCP and nothing of Seed's",
              now["mode"] == "dhcp" and not now["seeds"]["onTrial"] and not now["seeds"]["kept"], now)

    def fix(self, address):
        self.change("PUT", "", {"interface": NAME, "mode": "static", "address": address,
                                "netmask": "255.255.255.0", "gateway": "", "dns": []})

    def keep(self):
        self.change("POST", "/keep", {"interface": NAME, "address": self.settings()["seeds"]["address"]})


def ready():
    """Seed as someone finds it after a start: signed in, and the interface selected before anything is asked."""
    return Seed().sign_in().select()


def reverting():
    return out("systemctl", "is-active", f"seed-interface-revert@{NAME}.service", ok=False) == "active"


TRACE = "/sys/kernel/tracing"


def trace():
    """Has the kernel note each process and who started it, until the machine restarts."""
    with open(TRACE + "/buffer_size_kb", "w") as f:
        f.write("8192")
    for event in ("fork", "exec"):
        with open(f"{TRACE}/events/sched/sched_process_{event}/enable", "w") as f:
            f.write("1")


def started_by():
    """For a process number: its programs and those of the processes above it."""
    above, names = {}, {}
    for line in open(TRACE + "/trace", errors="replace"):
        if m := re.search(r"sched_process_fork: comm=(.*?) pid=(\d+) child_comm=.* child_pid=(\d+)", line):
            above[m[3]] = m[2]
            names.setdefault(m[2], [m[1]])
        elif m := re.search(r"sched_process_exec: filename=(.*?) pid=(\d+)", line):
            names.setdefault(m[2], []).append(m[1])

    def chain(pid):
        found, seen = [], set()
        while pid and pid not in seen:
            seen.add(pid)
            found.append("+".join(names.get(pid, ["?"])))
            pid = above.get(pid)
        return " < ".join(found)
    return chain


def no_denials():
    if not UBUNTU:
        check("SELinux is enforcing", out("getenforce") == "Enforcing", out("getenforce"))
    # Without the machine's name, which has "seed" in it.
    lines = out("journalctl", "-b", "--no-pager", "-o", "cat", "-k").splitlines()
    lines += out("journalctl", "-b", "--no-pager", "-o", "cat", "_TRANSPORT=audit", ok=False).splitlines()
    # With auditd the kernel's answers go to its own file.
    if os.path.exists("/var/log/audit/audit.log"):
        lines += open("/var/log/audit/audit.log", errors="replace").read().splitlines()
    audit = [l for l in lines if re.search(r"\btype=\d+ audit\(|\baudit(\[\d+\])?: |msg=audit\(|^AVC ", l)]
    check("the kernel's audit messages can be read", audit, "none found")
    chain, user = started_by(), out("id", "-u", "seed", ok=False)
    ours, others = [], {}
    for line in lines:
        if not re.search(r"avc: +denied|apparmor=.DENIED", line):
            continue
        pid = re.search(r"\bpid=(\d+)", line)
        by = chain(pid[1]) if pid else "?"
        if "seed" in line or "seed" in by or re.search(rf"\b(fs|a)?uid={user}\b", line):
            ours.append(f"{line}\n        started by: {by}")
        else:
            what = re.sub(r".*?(apparmor=|avc: )", r"\1", re.sub(r"\b(pid|ino)=\d+ ?", "", line))
            others.setdefault((what, by), []).append(line)
    for (what, by), found in others.items():
        print(f"      denied, not Seed's ({len(found)}x): {what}\n        started by: {by}")
    check("nothing about Seed was denied", not ours, "\n".join(ours[:20]))


def no_failed_units(leftover=None):
    failed = [l for l in out("systemctl", "--failed", "--no-legend", "--plain").splitlines() if "seed" in l]
    if leftover and any(l.split()[0] == leftover for l in failed):
        print(f"      EXCEPTION: {leftover} is listed as failed")
        failed = [l for l in failed if l.split()[0] != leftover]
    check("no unit of Seed failed", not failed, failed)


def install_package(folder):
    try:
        put_package(folder)
    except RuntimeError as e:
        raise Unusable(e) from e


def put_package(folder):
    package = glob.glob(f"/root/{folder}/*")[0]
    print("      package:", os.path.basename(package), out("dpkg-deb", "-f", package, "Version") if UBUNTU
          else out("rpm", "-qp", "--qf", "%{VERSION}-%{RELEASE}", package))
    if UBUNTU:
        # A test build has a lower number than the last release.
        out("apt-get", "install", "-y", "--allow-downgrades", package)
    elif os.path.exists("/usr/bin/seed"):
        out("rpm", "-U", "--oldpackage", package)
    else:
        out("dnf", "install", "-y", package)
    version = out("seed", "version")
    print("     ", version.replace("\n", " | "))
    if folder == "new":
        commit = open("/root/commit").read().strip()
        check(f"it was built from {commit}", commit[:8] in version, version)


def prepare(folder):
    """The spare card on DHCP, Seed from folder, and its account."""
    print(out("sh", "-c", ". /etc/os-release; echo $PRETTY_NAME; uname -r; systemctl --version | head -1"), NAME)
    if UBUNTU:
        with open("/etc/netplan/60-spare.yaml", "w") as f:
            f.write(f"network:\n  version: 2\n  ethernets:\n    spare:\n      match: {{macaddress: '{MAC}'}}\n"
                    "      dhcp4: true\n      optional: true\n      dhcp4-overrides: {route-metric: 900}\n")
        os.chmod("/etc/netplan/60-spare.yaml", 0o600)
        out("netplan", "apply")
        out("apt-get", "update")
    else:
        out("nmcli", "connection", "add", "type", "ethernet", "ifname", NAME, "con-name", "spare",
            "ipv4.route-metric", "900")
        out("nmcli", "connection", "up", "spare")
    want("the system's own address", DHCP)
    check("no file of Seed before it is installed", not files(), files())
    install_package(folder)
    seed = Seed()
    check("setup is asked for", seed.setup["needsSetup"], "it is not")
    with open("/var/lib/seed/setup/setup-code") as f:
        code = f.read().strip()
    seed.ask("POST", "/setup/complete", {"code": code, "username": "accept", "password": PASSWORD, "updates": "off"})
    out("seed", "interface", "approve", NAME)
    return seed.sign_in().select()


def install():
    prepare("new").shows_dhcp()


def content(path):
    """A file's hash. NetworkManager writes its files in /run anew at each start, with a new uuid."""
    data = open(path, "rb").read()
    if path.startswith("/run/NetworkManager/"):
        data = re.sub(rb"(?m)^(uuid|timestamp)=.*\n", b"", data)
    return hashlib.sha256(data).hexdigest()


def network():
    """Every address, how it was given, each route, and the system's own network files."""
    links = json.loads(out("ip", "-j", "-4", "addr"))
    folders = ("/etc/netplan", "/etc/NetworkManager", *FOLDERS)
    own = {p for d in folders for p in glob.glob(d + "/**", recursive=True) if os.path.isfile(p)}
    now = {"addresses": {l["ifname"]: [f"{a['local']}/{a['prefixlen']} {'dhcp' if a.get('dynamic') else 'fixed'}"
                                       for a in l["addr_info"]] for l in links},
           "routes": sorted(re.sub(r" expires \S+", "", r).strip() for r in out("ip", "-4", "route").splitlines()),
           "files": {p: content(p) for p in sorted(own)}}
    if not UBUNTU:
        now["profiles"] = {device: [name, out("nmcli", "-g", "ipv4.method", "connection", "show", name)]
                           for name, device in (l.rsplit(":", 1) for l in out(
                               "nmcli", "-t", "-f", "NAME,DEVICE", "connection", "show", "--active").splitlines())}
    return now


def show(now):
    for what in ("addresses", "routes", "profiles"):
        if what in now:
            print(f"      {what}: {json.dumps(now[what])}")
    print("      files:", *now["files"])


def rows():
    counts = {}
    for path in glob.glob("/var/lib/seed/**/*.db", recursive=True):
        db = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
        for (name,) in db.execute("SELECT name FROM sqlite_master WHERE type='table'").fetchall():
            if not name.startswith("sqlite_") and "_fts" not in name:
                counts[f"{path}:{name}"] = db.execute(f'SELECT count(*) FROM "{name}"').fetchone()[0]
        db.close()
    return counts


def devices():
    return sum(n for t, n in rows().items() if t.endswith(":devices"))


def lost(before, now, at=""):
    """Each value of before that is another one now, or gone."""
    if isinstance(before, dict) and isinstance(now, dict):
        return [x for k in before for x in lost(before[k], now.get(k, "gone"), f"{at}.{k}")]
    return [] if before == now else [f"{at}: {before} -> {now}"]


def install_last():
    seed = prepare("last")
    display = seed.ask("GET", "/settings")["displayOptions"]
    name = next(k for k in display if isinstance(display[k], bool))
    display[name] = not display[name]
    seed.ask("PUT", "/settings", {"displayOptions": display}, seed.csrf())
    # A free install has one profile.
    old = seed.ask("GET", "/profiles")["profiles"][0]
    seed.ask("PUT", f"/profiles/{old['id']}", {"name": "Accepted", "description": "written before the update",
                                               "isDefault": old["isDefault"]}, seed.csrf())
    settings = seed.ask("GET", "/settings")
    check(f"a setting was changed ({name})", settings["displayOptions"][name] == display[name], settings["displayOptions"])
    profiles = {p["id"]: p for p in seed.ask("GET", "/profiles")["profiles"]}
    check("a profile was renamed", any(p["name"] == "Accepted" for p in profiles.values()), list(profiles))
    # A trial is stored and sealed as a license key is, so it stands for one here.
    seed.ask("POST", "/license/trial", None, seed.csrf())
    end = time.monotonic() + 180
    while not devices() and time.monotonic() < end:
        time.sleep(3)
    check("a scan has stored a device", devices() > 0, devices())
    print("      before the machine restarts:")
    show(network())


def restart_last():
    """What a restart of the machine gives with the last release: the update is measured against it."""
    want("after a restart with the last release", DHCP)
    seed = Seed().sign_in()
    now = seed.ask("GET", "/license")
    check("Seed runs on its license", now["activated"] and now["canMintTokens"], now)
    check("the profile kept its new name", any(p["name"] == "Accepted" for p in seed.ask("GET", "/profiles")["profiles"]))
    time.sleep(5)
    with open(BEFORE, "w") as f:
        json.dump({"version": out("seed", "version"), "settings": seed.ask("GET", "/settings"),
                   "profiles": {p["id"]: p for p in seed.ask("GET", "/profiles")["profiles"]},
                   "selected": seed.selected(), "network": network(), "rows": rows()}, f)
    show(network())
    print(f"      {len(rows())} tables")


def licensed():
    now = Seed().sign_in().ask("GET", "/license")
    check("Seed still runs on its license", now["activated"] and now["canMintTokens"], now)


def helpers():
    for name in ("approve", "address"):
        unit = f"seed-interface-{name}.socket"
        check(f"{unit} listens", out("systemctl", "is-active", unit, ok=False) == "active")
        check("and its file is there", os.path.exists(f"/run/seed-interface-{name}.sock"))


def unchanged(leftover=None):
    before = json.load(open(BEFORE))
    check("another version is installed", out("seed", "version") != before["version"], before["version"])
    check("the service runs", out("systemctl", "is-active", "seed", ok=False) == "active")
    starts = out("systemctl", "show", "-p", "NRestarts", "--value", "seed")
    check("it did not crash", starts == "0", starts)
    seed = Seed()
    check("setup is not asked for again", not seed.setup["needsSetup"], "it is")
    seed.sign_in()
    print("ok    the account and its password still work")
    now = seed.selected()
    check(f"the selected interface is what a restart of the last release gives ({before['selected']})",
          now == before["selected"], now)
    diff = lost(before["settings"], seed.ask("GET", "/settings"))
    check("the settings are the same", not diff, diff)
    now = {p["id"]: p for p in seed.ask("GET", "/profiles")["profiles"]}
    diff = [f"{p['name']}: {k}" for i, p in before["profiles"].items() for k in ("name", "description")
            if now.get(i, {}).get(k) != p[k]]
    check("the profiles are still there", not diff, diff)
    counts = rows()
    fewer = {t: (n, counts.get(t)) for t, n in before["rows"].items() if counts.get(t, -1) < n}
    print("      tables with fewer rows, or gone:", fewer or "none")
    check("no profile, account, device or audit entry is gone",
          not [t for t in fewer if re.search("profile|user|audit|device", t)], fewer)
    now = network()
    show(now)
    diff = sorted(set(lost(before["network"], now) + lost(now, before["network"])))
    check("addresses, how they were given, routes and network files are those of a restart with the last release",
          not diff, diff)
    check("the interface is still approved", NAME in out("seed", "interface", "list").split())
    helpers()
    no_failed_units(leftover)
    # Only now: the selection of the start itself was measured above.
    seed.select().shows_dhcp()
    return seed


def update():
    ready().fix("10.77.0.74")
    want("on trial with the last release", "10.77.0.74/24")
    began = uptime()
    install_package("new")
    print(f"      the update took {uptime() - began:.0f} s")
    want("a trial of the last release ends", DHCP, 330)
    print(f"      {uptime() - began:.0f} s after the update began")
    licensed()
    # 0.310.0 had a timer for the end of a trial. The update takes its file away while it runs, and
    # systemd lists it as failed until the machine restarts. Take this exception out once the last
    # release has seed-interface-revert@.service without the timer.
    seed = unchanged(leftover=f"seed-interface-revert@{NAME}.timer")
    seed.fix("10.77.0.70")
    want("an address can be tried after the update", "10.77.0.70/24")
    seed.change("POST", "/end-trial", {"interface": NAME})
    want("and given back at once", DHCP)
    check("no file of Seed is left", not files(), files())
    seed.shows_dhcp()


def after_update():
    want("after a restart", DHCP)
    licensed()
    unchanged()


def uptime():
    return time.clock_gettime(time.CLOCK_BOOTTIME)


def disturb():
    """What must not move the end of a trial."""
    for _ in range(2):
        out("systemctl", "daemon-reload")
        time.sleep(5)
    for way in ("+1 hour", "-2 hours", "+1 hour"):
        out("date", "-s", way)
        time.sleep(3)
    for signal in ("KILL", "TERM"):
        out("systemctl", "kill", "-s", signal, f"seed-interface-revert@{NAME}.service")
        time.sleep(12)
        check(f"the service waits again after {signal}", reverting())
    check("the trial goes on", addresses() == ["10.77.0.70/24"], addresses())
    return ready()


def update_again():
    # The same package once more goes through the scripts of an update.
    again = glob.glob("/root/new/*")[0]
    if UBUNTU:
        out("apt-get", "install", "-y", "--reinstall", again)
    else:
        out("rpm", "-U", "--replacepkgs", again)
    seed = ready()
    now = seed.settings()["seeds"]
    check("an update leaves the trial as it is", now["onTrial"] and reverting()
          and addresses() == ["10.77.0.70/24"], (now, addresses()))
    helpers()
    return seed


def trial():
    """The five minutes, waited out: with an update in the middle, then with all that must not move the end."""
    five_minutes(update_again)
    five_minutes(disturb)


def five_minutes(meanwhile):
    seed = ready()
    seed.fix("10.77.0.70")
    began = uptime()
    want("on trial", "10.77.0.70/24")
    now = seed.settings()["seeds"]
    check("the page shows the trial, and that it can be kept", now["onTrial"] and now["canKeep"], now)
    check("the service that goes back waits", reverting())
    seed = meanwhile()
    time.sleep(max(0, began + 270 - uptime()))
    check("still there after four and a half minutes", addresses() == ["10.77.0.70/24"], addresses())
    want("back by itself when the five minutes are over", DHCP, 90)
    took = uptime() - began
    check("after five minutes, neither earlier nor later", 298 <= took <= 312, f"{took:.0f} s")
    print(f"      after {took:.0f} s")
    check("no file of Seed is left", not files(), files())
    seed.shows_dhcp()
    no_failed_units()


def fall_asleep():
    """A trial starts. The host then has the machine sleep, which would cut this step off."""
    ready().fix("10.77.0.75")
    began = uptime()
    want("on trial", "10.77.0.75/24")
    with open(ASLEEP, "w") as f:
        json.dump({"began": began, "slept": uptime() - time.monotonic()}, f)


def awake():
    """After a sleep in the middle of the trial, or past its end."""
    before = json.load(open(ASLEEP))
    slept = uptime() - time.monotonic() - before["slept"]
    print(f"      slept for {slept:.0f} s, {uptime() - before['began']:.0f} s after the trial began")
    check("the machine slept", slept > 60, f"{slept:.0f} s")
    if slept < 300:
        check("still on trial", addresses() == ["10.77.0.75/24"] and reverting(), addresses())
    want("back by itself", DHCP, 330)
    took = uptime() - before["began"]
    print(f"      after {took:.0f} s, sleep included")
    if slept < 300:
        check("after five minutes, neither earlier nor later", 298 <= took <= 312, f"{took:.0f} s")
    else:
        woke = took - slept
        check("soon after it woke up", woke < 60, f"{woke:.0f} s awake in all")
    check("no file of Seed is left", not files(), files())
    ready().shows_dhcp()
    no_failed_units()


def is_kept(seed, address):
    want("kept", address)
    now = seed.settings()
    check("the page shows it as kept", now["seeds"]["kept"] and not now["seeds"]["onTrial"]
          and now["mode"] == "static", now)
    # Without the service nothing goes back later; trial() has shown that it is the one that does.
    time.sleep(3)  # it looks each second whether there is still a trial
    check("no service goes back", not reverting())
    check("Seed's file is one that a restart leaves", files() and all(f.startswith("/etc/") for f in files()), files())
    print("     ", *files())
    no_failed_units()


def keep():
    seed = ready()
    seed.fix("10.77.0.71")
    want("on trial", "10.77.0.71/24")
    seed.keep()
    is_kept(seed, "10.77.0.71/24")


def after_restart():
    is_kept(ready(), "10.77.0.71/24")


def back():
    seed = ready()
    seed.change("POST", "/reset", {"interface": NAME})
    want("back to the system's own settings", DHCP)
    check("no file of Seed is left", not files(), files())
    seed.shows_dhcp()


def cut_trial():
    seed = ready()
    seed.fix("10.77.0.72")
    want("on trial, and the machine restarts", "10.77.0.72/24")
    check("it is a trial", seed.settings()["seeds"]["onTrial"])


def after_cut_trial():
    want("the restart ended the trial", DHCP)
    check("no file of Seed is left", not files(), files())
    ready().shows_dhcp()
    no_failed_units()


def keep_again():
    seed = ready()
    seed.fix("10.77.0.73")
    want("on trial", "10.77.0.73/24")
    seed.keep()
    is_kept(seed, "10.77.0.73/24")


def uninstall():
    said = out(*(("apt-get", "remove", "-y", "seed") if UBUNTU else ("dnf", "remove", "-y", "seed")))
    print(said[-1200:])
    want("the system's own address again", DHCP)
    nothing_left("not every interface that Seed changed is as it was before" in said)


def nothing_left(warned=False):
    check("no file of Seed's addresses", not files(), files())
    units = out("systemctl", "list-units", "--all", "--no-legend", "--plain", "seed*")
    check("no unit of Seed is loaded", not units, units)
    links = [p for p in glob.glob("/etc/systemd/system/**/seed*", recursive=True)]
    check("no link to a unit of Seed", not links, links)
    check("no program", not os.path.exists("/usr/bin/seed"))
    left = glob.glob("/run/seed*")
    # On purpose: a removal that warns of an interface that could not go back keeps the
    # helper's folder, with the note that Seed installed again needs to finish that.
    if warned and left == ["/run/seed-interface"] and glob.glob("/run/seed-interface/*.back"):
        print("      the helper's folder stays, as the removal warned:", *os.listdir("/run/seed-interface"))
        return
    check("nothing in /run", not left, left)


def after_uninstall():
    want("after a restart without Seed", DHCP)
    nothing_left()
    # By design a removal keeps the data; only dpkg's purge deletes it.
    print("      kept on purpose:", *sorted(glob.glob("/etc/seed*") + glob.glob("/var/lib/seed*")
                                            + glob.glob("/var/lib/.seed*") + glob.glob("/var/log/seed*")))


def purge():
    out("apt-get", "purge", "-y", "seed")
    left = [p for d in ("/etc", "/var/lib", "/var/log", "/usr/share", "/run") for p in glob.glob(d + "/seed*")
            + glob.glob(d + "/.seed*")]
    check("nothing is left after a purge", not left, left)
    account = subprocess.run(("getent", "passwd", "seed"), stdout=subprocess.PIPE, text=True).stdout
    check("no account of Seed", not account, account)


def main(step):
    try:
        trace()
    except OSError as e:
        note(f"processes can't be followed: {e}")
    try:
        globals()[step.replace("-", "_")]()
    except Unusable as e:
        note(e)
        return 2
    except Exception as e:
        note(f"the step ended before its last check: {e!r}")
        traceback.print_exc()
    # Each step, so that one that ended early is looked at too.
    try:
        no_denials()
    except Exception as e:
        note(f"the denials could not be read: {e!r}")
    return 3 if wrong else 0


sys.exit(main(sys.argv[1]))
