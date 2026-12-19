# CGO build strategy — libpcap blast radius & build speed

**Status:** Implemented — Capture port shipped in Phase 6 S1a/S1b (2026-06-03; findings 2026-06-01)
**Scope:** Why seed links libpcap (CGO), where that cost lands, and how to keep
builds fast. Records the four findings from the 2026-06-01 build audit and the
plan to shrink the CGO blast radius behind a `Capture` port (executes with the
Phase 6 `discovery`/`sap` extraction — see `PHASE3_RECONCILE_PROPOSAL.md` §5).

---

## 1. Why CGO at all

seed has **no `#cgo` directives of its own**. CGO is pulled in transitively by
`github.com/gopacket/gopacket/pcap`, whose `pcap_unix.go` / `pcap_darwin.go`
carry `#cgo LDFLAGS: -lpcap`. Live packet capture (DHCP rogue detection, CDP/EDP/
LLDP discovery, VLAN traffic sampling) needs libpcap, so `CGO_ENABLED=1` is
required for those features. The Windows build is already `CGO_ENABLED=0`
(`mk/build.mk`) — capture is a no-op there.

> Contrast: **stem** ships `CGO_ENABLED=0` (pure-Go gopacket, no libpcap). seed
> could in principle do the same for everything _except_ live capture — see §4.

## 2. The four findings (2026-06-01 audit)

| # | Finding | Disposition |
| --- | --- | --- |
| 1 | **Local incremental builds are already fast** — once the build cache is warm, a rebuild after editing a CGO-tainted package is **<0.1s**. The "57s" seen during the audit was a _one-time cold-cache_ CGO compile (libpcap cgo stubs + first external link), caused by thrashing the cache with killed concurrent builds. | No action — don't `go clean -cache`; don't run many concurrent full builds. |
| 2 | **CI recompiles from cold on every run** — the `setup-go` composite had `cache: false` and there was **no `actions/cache`** step, while CI overrides `GOCACHE`/`GOMODCACHE` to workspace paths that were never persisted. Every job paid the full CGO+libpcap compile/link each run. | **Fixed** — `setup-go` now persists the build + module caches (path-discriminated, go.sum + per-commit keyed). |
| 3 | **CGO blast radius is large** — `gopacket/pcap` is imported by `dhcp`, `services/discovery`, and `diagnostics/vlan`, and fans up to **11 packages** (incl. `api`, `diagnostics`, `pipeline`, `security`, `cmd/seed`). Every CGO-tainted _test binary_ re-links libpcap, so a cold `go test ./...` does many slow external links. | **Planned** — `Capture` port (§3 below). Executes with Phase 6 because `discovery` (the dominant importer) is a HOT zone; until it moves, the taint keeps flowing up regardless of `dhcp`/`vlan`. |
| 4 | **`ld: warning: ignoring duplicate libraries: '-lpcap'`** — gopacket declares `#cgo darwin LDFLAGS: -lpcap` in **both** `pcap_darwin.go` and `pcap_unix.go`, so macOS links it twice. | Upstream, darwin-only, cosmetic (the linker ignores the dup). Not fixable without forking gopacket — **ignore**. |

## 3. Plan: live capture behind a `Capture` port

The capability-first way to shrink the blast radius (finding #3): make libpcap an
_adapter_, not a deep dependency. Today every package that does discovery/DHCP/
VLAN capture imports `gopacket/pcap` directly, so CGO taints them and everything
above them. Instead:

```text
internal/<feature>/ports.go      Capture port (interface): OpenLive, ReadPacket, Close, ...
internal/capture/pcap/        the ONLY package importing gopacket/pcap (CGO lives here)
internal/capture/nullcapture/ CGO-free stub (returns "capture unavailable") for CGO_ENABLED=0
internal/app/                      wires the real pcap adapter into the features
```

Result: only `internal/capture/pcap` and the final `cmd/seed` binary need
CGO. The domain packages (`dhcp`, `discovery`, `vlan`, and everything that
imports them — `api`, `diagnostics`, `pipeline`, `security`) compile and **test** with
`CGO_ENABLED=0`, so `go test ./...` stops re-linking libpcap across ~11 packages.

### Sequencing (why not now)

- The dominant importer is `services/discovery` (the 24.5K-line monolith), a
  **HOT zone** and explicitly **Phase 6** per `PHASE3_RECONCILE_PROPOSAL.md` §5 and
  the development-policy "do not touch" list. Touching it now risks colliding with the
  active discovery/NMS workstream.
- Extracting only the cold importers (`dhcp`, `vlan`) would establish the
  `Capture` port + a dedicated `internal/capture` package but yield **little build-speed
  payoff**, because `discovery` keeps libpcap flowing up into `api`/`services`/
  `cmd`. The test-speed win only materializes once _all three_ importers sit
  behind the port.
- Therefore: design the `Capture` port as a standalone `internal/capture` package
  (no feature migration required to establish the precedent), and complete the pcap move as part of the **Phase 6
  discovery split**, where
  `dhcp`/`vlan`/`discovery` all migrate together.

### Acceptance criteria — DONE (Phase 6 S1a #1487 + S1b)

The `Capture` port shipped in two slices: S1a created `internal/capture`
(port + `pcap`/`nullcapture` adapters); S1b migrated the six seam files
(`discovery` cdp/lldp/edp, `dhcp` monitor/rogue, `vlan` traffic) onto the
injected `capture.Opener` and added the enforcement gates.

- [x] Exactly one package imports `gopacket/pcap` (`internal/capture/pcap`).
- [x] `go build ./...` with `CGO_ENABLED=0` succeeds (the null adapter is wired;
      the build-tagged `internal/capture/pcap` is skipped under `CGO_ENABLED=0`
      on non-Windows). `CGO_ENABLED=1` (and any Windows build) keep live capture.
- [x] `go build`/`go test` for `dhcp`/`discovery`/`vlan` run `CGO_ENABLED=0` —
      `dhcp`/`vlan` test binaries no longer link libpcap (≈0.02s vs seconds).
- [x] Golden HTTP suite unchanged; capture features behave identically with the
      real adapter (the composition root injects `pcap.New()` via a build-tagged
      `defaultCaptureOpener`).
- [x] `depguard`: `gopacket/pcap` denied outside `internal/capture/pcap`.
- [x] CI gate: a `CGO_ENABLED=0 go build ./...` step in the Backend (Go) job.

**Capture-port wiring:** capture-using constructors take functional options
(`WithCapture`), defaulting to the CGO-free no-op so existing call sites and
tests are unchanged; the composition root (`internal/api`) injects the
build-tagged real adapter via `defaultCaptureOpener` (`wire_capture_real.go`
`//go:build cgo || windows`; `wire_capture_null.go` `//go:build !cgo && !windows`).

## 4. CI caching (finding #2 — shipped)

The fleet's shared `setup-go` composite (`MustardSeedNetworks/.github`) now:

1. resolves the active `GOCACHE`/`GOMODCACHE` (honoring per-job overrides),
2. persists both via `actions/cache` using the official Go pattern (saving on
   the default branch only) —
   key `${os}-go-${pathtag}-${hash(go.sum)}` with a `${os}-go-${pathtag}-`
   `restore-keys` prefix fallback,
3. still runs `go mod download`.

The expensive, code-independent CGO objects (libpcap cgo stubs + stdlib) depend
on toolchain + `go.sum`, not app code, so a `go.sum`-keyed cache keeps them warm
across runs — only changed packages recompile (cheap pure-Go work). A `go.sum`
key (rather than per-commit) avoids churning hundreds-of-MB cache entries that
would accelerate LRU eviction. The `pathtag` prevents the workspace-`GOCACHE`
jobs from colliding with default-path jobs on a shared key (actions/cache
restores to the saved path, so a mismatch would leave a job cold).

## 5. Operational notes

- **Don't `go clean -cache`** and **don't run several `go build ./...`
  concurrently** — both force the one-time cold CGO cost (finding #1).
- Cross-compilation already wires the C cross-toolchain (`CC=x86_64-linux-gnu-gcc`,
  `aarch64-linux-gnu-gcc`) in `mk/build.mk`; the canonical release path is
  goreleaser-cross.
- Local builds link libpcap **dynamically** (default). Release builds link a
  source-built static libpcap (`release.yml`, `.goreleaser.yml`): one Linux
  binary ships in both the `.deb` and the `.rpm`, and a dynamic link built in
  the Debian-family release container needs `libpcap.so.0.8`, which Fedora
  does not provide (#2978).
