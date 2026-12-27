# ADR-0012: Wi-Fi monitor-mode capture port + 802.11 decode pipeline

**Status:** Accepted — 2026-06-05 · capture port + CGO-free 802.11 decode
(`internal/wifi/{capture,dot11,visibility}`) + SSID→AP→BSSID airspace hierarchy implemented; opt-in and unreleased
(monitor capture runs only after an operator starts it on the Wi-Fi page, empty airspace otherwise). Full
client-tracking + W1–W6 feature surface still pending.

## Context

Today's Wi-Fi is OS-level scanning only (`internal/wifi` shells to `airport`/`nmcli`/`iw`): a
flat neighbor-AP list of SSID/BSSID/signal/channel/security. There is no frame capture, no
802.11 decode, and no client tracking (`ClientCount` is hardcoded `0`). The owner wants Wi-Fi to
be **as good as or better than wired discovery + topology**: channel-hop every channel,
capture **802.11 management frames**, fully decode them, and present a **cross-referenced
SSID → AP → BSSID → client hierarchy** with capability/IE decode (HT/VHT/HE/EHT, 802.11k RRM
neighbor reports, 802.11r FT, country/regulatory), client associations down to the BSSID, plus
co-channel / adjacent-channel interference analysis. This is also the data source for the
anomaly engine (ADR-0011).

Constraints: raw 802.11 capture needs a **monitor-mode-capable adapter + root/CAP_NET_RAW +
libpcap (CGO)**. It is reliable on **Linux**; on **Windows/macOS it is best-effort via a
third-party USB adapter** (the built-in macOS card cannot — Apple blocks raw frames). The
existing capture port (`internal/capture`, libpcap behind a CGO build tag, null stub under
CGO=0) already proves the seam used by wired discovery (LLDP/CDP/EDP), DHCP, and VLAN sampling.

## Decision

Extend the existing `internal/capture` port with a **Wi-Fi monitor-mode source**, splitting two
concerns so the OS-specific surface stays tiny:

- **(a) Capture + decode = OS-agnostic.** Capture runs over any monitor-capable **radiotap**
  interface via libpcap (CGO). Decode is **CGO-free** — gopacket's `layers.RadioTap` and
  `layers.Dot11*` are pure Go — so the decoder, the SSID→AP→BSSID→client model, the
  co-/adjacent-channel interference analysis, and the anomaly rules are all pure-Go and **fully
  unit-tested off-target** (macOS dev) against captured-frame fixtures. Same code path on
  Linux/Windows/macOS.
- **(b) Monitor-mode ENABLEMENT = per-OS best-effort helper, isolated.** Linux nl80211/`iw` is
  first-class (auto-enable + the active-diagnostic "+1s" — station dump, association probe,
  RTS/CTS test — registered as capabilities per ADR-0002/0011). Windows (Npcap) and macOS are
  best-effort. A **"bring-your-own monitor interface"** escape hatch lets a user pre-set the
  adapter to monitor mode and we capture it by name — so the full feature works wherever a
  radiotap interface exists, even where auto-enable doesn't.
  **Amended 2026-12-23 (D-SEED-307):** on Linux Seed no longer converts the managed interface.
  It adds a monitor interface of its own (`seedmon0`) through nl80211, with the managed link
  down and the radio's P2P device paused, because an Intel 8260 otherwise hears one channel or
  none. What to give back is written in that interface's alias, so `seed interface
  restore-wifi`, which the service runs whenever it ends, undoes it after a kill too. The Seed
  that took the card remembers it as well, in case the interface or its alias goes. A
  `seedmon0` without that alias is never deleted: Start then names the command that removes it,
  since nothing tells another program's from one a kill left unmarked. A card is taken only if
  its link is up, no bond or bridge holds it, NetworkManager or systemd-networkd manages it
  (they put its addresses and routes back), and it is not the host's only way out in IPv4 or
  IPv6.
  **Amended 2026-12-27 (D-SEED-307):** for now a card is taken only while it is not connected.
  One with a carrier, one that is still signing in, and one that NetworkManager has on a network
  or on its way to or from one, is refused before anything changes. A capture whose card joins a
  network meanwhile ends. The kernel's word comes first, because NetworkManager can go on
  calling a card connected while a capture has it. Giving a card back asks none of this.
  Before a card associates only NetworkManager tells that it is joining; beside systemd-networkd
  nothing does. So Seed does not take a card within 30 seconds of its going back: a start is
  refused, and a capture that resumes by itself waits, also after a restart of Seed.
  Capture stays 250 ms on each channel the card and the regulatory domain allow for
  listening, so an access point has two chances to be heard per visit; it sends nothing.
  NetworkManager can take the lost link for a failure and switch the card on during a capture.
  NetworkManager alone was measured to do it four times in 67 s, and once more in the twelve
  minutes after. **Amended 2026-12-27 (D-SEED-409):** Seed does not switch it off again. The capture
  ends and the card goes back, also when only a P2P device is started on the radio. Seed tries
  again after the 30 seconds; after three captures in a row that ended this way, only the operator
  starts the next. One that had run for a day begins a new count.
  Asking NetworkManager to leave the card alone was rejected: after a crash the host could stay
  without Wi-Fi. systemd-networkd documents the same only for `ActivationPolicy=always-up`,
  where a capture would end within seconds; that is not tested.
  **Amended 2026-12-24 (D-SEED-307):** the operator starts and stops the capture on the Wi-Fi
  page; the environment settings are gone, and bring-your-own monitor interfaces with them, so
  capture is Linux-only until macOS and Windows get a way of their own (seed#4575). Start is
  refused over a connection that uses the card, and over one whose path Seed cannot tell (a
  proxy on this host, a tunnel) unless another interface has a default route. After a restart
  the capture comes back only once the host's default route uses another interface, and Seed
  stops trying after three failures within ten minutes. One that fails a little less often is
  tried again without end. A running capture ends when the card's approval or the license
  goes, the host loses, in IPv4 or IPv6, the other way to its network it had, or someone
  removes `seedmon0`, as `seed interface restore-wifi` does. The operator then starts it
  again, not Seed. Why it ended is stored, so the page still says so after a restart.
- **Channel hopper** — async loop across the regulatory-permitted 2.4/5/6 GHz
  channels, aggregating decoded frames per channel; feeds the model continuously.
- **Domain model** — beacons/probe-responses build the SSID→AP→BSSID tree (capabilities/IEs,
  RRM/FT, country); association/data frames populate clients keyed by MAC, cross-referenced down
  to the BSSID. Channel occupancy + retry/airtime feed co-channel/adjacent-channel detection.
- **Runs on the jobs spine (ADR-0005)** as a scan job kind (aligns with the existing
  `wifi-discovery-scan` kind; the monitor-capture scan extends it or lands as `wifi-capture-scan`),
  with SSE progress and cancellation.
- **Graceful degrade.** Under CGO=0, no monitor-capable interface, or an unsupporting platform,
  the feature falls back to today's OS-level neighbor-AP scan (the existing path becomes the
  degrade tier) and reports reduced fidelity rather than failing.
- **Pro-gated** (`wifi_management_capture` / `wifi_association_forensics`, already reserved in the
  license validator); Free/Starter keep the OS-scan + channel-utilization indicator.
  _Amended 2026-09-26 (#2351):_ the rules now also run on scan results, so the gate moved.
  Free keeps the scan, Starter gets the airspace tree and anomalies (`wifi_analysis`), and
  Pro sees the clients under each BSS (`wifi_association_forensics`). `wifi_management_capture`
  was deleted.
- **Build-tagged** real vs null capture mirrors the established `wire_capture_real.go` /
  `wire_capture_null.go` split; new DTOs are camelCase (ADR-0010) via code-first schema (ADR-0008).

## Consequences

- Wi-Fi reaches wired-discovery-grade richness (a real, frame-fed, cross-referenced model) and
  becomes the first rule source for the anomaly engine (ADR-0011).
- Keeping decode/model/anomaly CGO-free means the bulk of the subsystem is fast, deterministic,
  and unit-tested on any dev machine; only the live capture handle needs libpcap.
- The only OS-specific code is monitor-mode _enablement_, isolated behind a small helper with a
  BYO-interface fallback — so Windows/macOS third-party adapters use the identical engine, with
  success gated on the user's driver, not on our code.
- **Validation needs real monitor-mode hardware** (Linux box / CI), exactly like the wired pcap
  path — a known-good split, not a new risk class. macOS/Windows third-party monitor mode stays
  best-effort and is not the validated reference.
- The legacy OS-scan path is retained (now the graceful-degrade tier), not deleted.
- A new Pro capability + scan job kind + schema DTOs are added; the channel hopper introduces
  timing/coverage considerations (beacons ~100 ms vs a 250 ms stay) to validate on hardware.
