"""One step of the acceptance run, as root in the machine. Seed is used as its page uses it."""
import glob, hashlib, http.cookiejar, json, os, re, sqlite3, ssl, subprocess, sys, time, urllib.error, urllib.request

MAC = "52:54:00:77:00:01"
DHCP = "10.77.0.100/24"
PASSWORD = open("/root/password").read().strip()
BEFORE = "/root/before.json"
UBUNTU = os.path.exists("/usr/bin/apt-get")
FOLDERS = ("/run/systemd/network", "/etc/systemd/network", "/run/NetworkManager/system-connections",
           "/etc/NetworkManager/system-connections")


def out(*cmd, ok=True):
    done = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    if ok and done.returncode:
        # The package prints a link with the one-time setup code.
        said = "\n".join(l for l in done.stdout.splitlines() if "://" not in l)
        sys.exit(f"WRONG {' '.join(cmd)}: {done.returncode}\n{said[-3000:]}")
    return done.stdout.strip()


def check(what, good, seen=""):
    if not good:
        sys.exit(f"WRONG {what}: {seen}")
    print(f"ok    {what}", flush=True)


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
                    sys.exit(f"WRONG Seed does not answer: {e}")
                time.sleep(1)

    def ask(self, method, path, body=None, headers=None):
        data = None if body is None else json.dumps(body).encode()
        req = urllib.request.Request("https://127.0.0.1:8443/api/v1" + path, data, method=method,
                                     headers={"Content-Type": "application/json", **(headers or {})})
        try:
            with self.web.open(req, timeout=150) as answer:
                return json.loads(answer.read() or b"{}")
        except urllib.error.HTTPError as e:
            sys.exit(f"WRONG {method} {path}: {e.code} {e.read().decode()[:1500]}")

    def sign_in(self):
        self.ask("POST", "/auth/login", {"username": "accept", "password": PASSWORD})
        return self

    def csrf(self):
        return {"X-CSRF-Token": self.ask("GET", "/auth/csrf")["token"]}

    def change(self, method, path, body):
        csrf = self.csrf()
        token = self.ask("POST", "/auth/step-up", {"password": PASSWORD}, csrf)["token"]
        return self.ask(method, "/telemetry/ipconfig/settings" + path, body, {**csrf, "X-Seed-Step-Up": token})

    def selected(self):
        return self.ask("GET", "/interface")["interface"]

    def select(self):
        """As the page does. A start of the service forgets it, in the last release too."""
        self.ask("PUT", "/interface", {"interface": NAME}, self.csrf())
        now = self.selected()
        check(f"{NAME} is selected in Seed", now == NAME, now)
        return self

    def settings(self):
        return self.ask("GET", f"/telemetry/ipconfig/settings?interface={NAME}")

    def fix(self, address):
        self.change("PUT", "", {"interface": NAME, "mode": "static", "address": address,
                                "netmask": "255.255.255.0", "gateway": "", "dns": []})

    def keep(self):
        self.change("POST", "/keep", {"interface": NAME, "address": self.settings()["seeds"]["address"]})


def no_denials():
    if not UBUNTU:
        check("SELinux is enforcing", out("getenforce") == "Enforcing", out("getenforce"))
    lines = subprocess.run(("journalctl", "-b", "--no-pager"), stdout=subprocess.PIPE, text=True).stdout.splitlines()
    # With auditd the kernel's answers go to its own file.
    if os.path.exists("/var/log/audit/audit.log"):
        lines += open("/var/log/audit/audit.log", errors="replace").read().splitlines()
    audit = [l for l in lines if re.search(r"\btype=\d+ audit\(|\baudit(\[\d+\])?: |msg=audit\(", l)]
    check("the kernel's audit messages can be read", audit, "none found")
    seen = [l for l in lines if re.search(r"avc: +denied|apparmor=.DENIED", l) and "seed" in l]
    check("nothing about Seed was denied", not seen, "\n".join(seen[:20]))


def no_failed_units():
    failed = [l for l in out("systemctl", "--failed", "--no-legend", "--plain").splitlines() if "seed" in l]
    check("no unit of Seed failed", not failed, failed)


def install_package(folder):
    package = glob.glob(f"/root/{folder}/*")[0]
    print("      package:", os.path.basename(package), out("dpkg-deb", "-f", package, "Version") if UBUNTU
          else out("rpm", "-qp", "--qf", "%{VERSION}-%{RELEASE}", package))
    if UBUNTU:
        os.environ["DEBIAN_FRONTEND"] = "noninteractive"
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
    now = prepare("new").settings()
    check("the page shows DHCP and nothing of Seed's",
          now["mode"] == "dhcp" and not now["seeds"]["onTrial"] and not now["seeds"]["kept"], now)


def network():
    """Every address and route, and the system's own network files."""
    links = json.loads(out("ip", "-j", "-4", "addr"))
    own = [p for d in ("/etc/netplan", *FOLDERS) for p in glob.glob(d + "/**", recursive=True) if os.path.isfile(p)]
    return {"addresses": {l["ifname"]: [a["local"] for a in l["addr_info"]] for l in links},
            "routes": sorted(re.sub(r" expires \S+", "", r) for r in out("ip", "-4", "route").splitlines()),
            "files": {p: hashlib.sha256(open(p, "rb").read()).hexdigest() for p in sorted(own)}}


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
    out("systemctl", "restart", "seed")
    seed = Seed().sign_in()
    now = seed.ask("GET", "/license")
    check("Seed runs on its license", now["activated"] and now["canMintTokens"], now)
    time.sleep(5)
    with open(BEFORE, "w") as f:
        json.dump({"version": out("seed", "version"), "settings": settings, "profiles": profiles, "selected": seed.selected(),
                   "network": network(), "rows": rows()}, f)
    print(f"      {len(rows())} tables")


def on_free(first):
    now = Seed().sign_in().ask("GET", "/license")
    check("the stored license no longer opens, so Seed runs on Free",
          now["tier"] == "Free" and not now["activated"] and now["reason"] == "malformed", now)
    check("Seed names the file and the command", now["fix"]["file"] and "license activate" in now["fix"]["command"], now)
    check("it does not offer a second trial", not now.get("trialAvailable"), now)
    print("     ", json.dumps({k: now.get(k) for k in ("reason", "fix", "previousTier", "historyTier", "historyUntil")}))
    if first:
        check("it says on which edition it ran before", now.get("previousTier"), now)


def unchanged():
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
    diff = lost(before["network"], network())
    check("no address, route or network file changed", not diff, diff)
    check("the interface is still approved", NAME in out("seed", "interface", "list").split())
    for unit in ("seed-interface-approve.socket", "seed-interface-address.socket"):
        check(f"{unit} listens", out("systemctl", "is-active", unit, ok=False) == "active")
    no_failed_units()
    return seed


def update():
    install_package("new")
    on_free(True)
    seed = unchanged().select()
    seed.fix("10.77.0.70")
    want("an address can be tried after the update", "10.77.0.70/24")
    seed.change("POST", "/end-trial", {"interface": NAME})
    want("and given back at once", DHCP)
    check("no file of Seed is left", not files(), files())
    no_denials()


def after_update():
    want("after a restart", DHCP)
    on_free(False)
    unchanged()


def trial():
    seed = Seed().sign_in()
    seed.fix("10.77.0.70")
    began = time.monotonic()
    want("on trial", "10.77.0.70/24")
    now = seed.settings()["seeds"]
    check("the page shows the trial, and that it can be kept", now["onTrial"] and now["canKeep"], now)
    time.sleep(max(0, began + 270 - time.monotonic()))
    check("still there after four and a half minutes", addresses() == ["10.77.0.70/24"], addresses())
    want("back by itself when the five minutes are over", DHCP, 90)
    print(f"      after {time.monotonic() - began:.0f} s")
    check("no file of Seed is left", not files(), files())
    now = seed.settings()
    check("the page shows DHCP again", now["mode"] == "dhcp" and not now["seeds"]["onTrial"], now)
    no_failed_units()


def keep():
    seed = Seed().sign_in()
    seed.fix("10.77.0.71")
    want("on trial", "10.77.0.71/24")
    seed.keep()
    now = seed.settings()["seeds"]
    check("kept", now["kept"] and not now["onTrial"], now)
    time.sleep(330)
    want("still there after the five minutes", "10.77.0.71/24")
    print("     ", *files())


def after_restart():
    want("after a restart of the machine", "10.77.0.71/24")
    now = Seed().sign_in().settings()
    check("the page shows it as kept", now["seeds"]["kept"] and now["mode"] == "static", now)
    no_failed_units()
    no_denials()


def back():
    seed = Seed().sign_in().select()
    seed.change("POST", "/reset", {"interface": NAME})
    want("back to the system's own settings", DHCP)
    check("no file of Seed is left", not files(), files())
    now = seed.settings()
    check("the page shows DHCP", now["mode"] == "dhcp" and not now["seeds"]["kept"], now)


def cut_trial():
    Seed().sign_in().select().fix("10.77.0.72")
    want("on trial, and the machine restarts", "10.77.0.72/24")


def after_cut_trial():
    want("the restart ended the trial", DHCP)
    check("no file of Seed is left", not files(), files())
    no_failed_units()


def keep_again():
    seed = Seed().sign_in().select()
    seed.fix("10.77.0.73")
    want("on trial", "10.77.0.73/24")
    seed.keep()
    want("kept", "10.77.0.73/24")
    check("Seed has a file for it", files())
    no_denials()


def uninstall():
    print(out(*(("apt-get", "remove", "-y", "seed") if UBUNTU else ("dnf", "remove", "-y", "seed")))[-1200:])
    want("the system's own address again", DHCP)
    nothing_left()


def nothing_left():
    check("no file of Seed's addresses", not files(), files())
    units = out("systemctl", "list-units", "--all", "--no-legend", "--plain", "seed*")
    check("no unit of Seed is loaded", not units, units)
    links = [p for p in glob.glob("/etc/systemd/system/**/seed*", recursive=True)]
    check("no link to a unit of Seed", not links, links)
    check("no program", not os.path.exists("/usr/bin/seed"))
    left = [p for p in glob.glob("/run/seed*")]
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


globals()[sys.argv[1].replace("-", "_")]()
