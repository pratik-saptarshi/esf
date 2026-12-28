# ESF + CubeSandbox on KVM inside Colima — evidence

Date: 2026-12-07
Repo: `$ESF_REPO` (develop @ 85a6f67; no tracked changes)
Runtime: Colima VM, Ubuntu 24.04.4 aarch64, 8 CPU, 32 GiB, nested KVM
Cube: v0.7.3 arm64 (commit 4411c96b)
Spec: `SPEC.md`

## Milestones

| Milestone | Result | Evidence |
| --- | --- | --- |
| A0 baseline | PASS | `logs/a0-baseline.log` — `/dev/kvm`, kvm dmesg, no Cube services/ports |
| A1 XFS | PASS | `logs/a1-xfs.log`, `logs/m2-xfs-quota-migrated.log` — 51 G XFS loop image, `reflink=1`, `prjquota`, 49 G free, fstab verified |
| A2 install | PASS | `logs/a2-install.log` — Cube v0.7.3 arm64, control target active, API :3000 |
| A3 KVM lifecycle | PASS | `logs/a3-lifecycle.log` — create/exec `aarch64`/destroy, count 0; reviewer-reported `/dev/kvm` fds (`kvm-vm`, `kvm-vcpu`) |
| A4 ESF tools | PASS (smoke, netprobe, agent binary/version) | `logs/a6-cube-smoke-https.log`, `logs/a4-cube-netprobe-dnsfix2.log`, `logs/m1-agent-spike.log`; model endpoints were unreachable, so no model-backed run |
| A5 ESF arm64 template | **BLOCKED** (source gates; build attempt deferred) | `deploy/cube/Dockerfile` lines 39/53/60/88 are `test "$TARGETARCH" = amd64`; `deploy/cube/README.md` says arm64 inventory is missing |
| A6 ESF Cube run | PASS | `logs/a6-run.log`, `run/data/runs/cube-conformance-1/` |
| M3 security | PASS for API auth; egress/non-root deferred | `logs/m3-run.log`, `run/data/runs/m3-conformance-1/`, `logs/m2-dns-unit.log` |

## Key results

- `/dev/kvm` present; kvm initialized (`IPA Size Limit: 40 bits`, GICv3).
- `/data/cubelet` = XFS on a 51 G loop image, `reflink=1`, `prjquota`,
  project 42 hard limit 45 G over the whole `/data/cubelet` tree; fstab mount
  verified on a clean boot.
  Previous image kept as `cubelet-xfs.img.pre-quota`.
- Cube control-plane services active: cubemaster, cube-api, cubelet, cube-proxy, lifecycle manager, MySQL/Redis/MinIO.
- Template `local-python-envd` (`tpl-04b27f5683fa4e1380a58122`) READY: `python:3.12` + envd + exposed 49983/49999.
- `cube-smoke`: PASS — sandbox created, command exec `aarch64`, cleanup 0.
- `cube-netprobe`: PASS after DNS fix — default host unreachable; allowlisted host reachable; deny-internet + allow-host reachable with internet denied.
- ESF Cube provider conformance run `cube-conformance-1`:
  - `factory_result = SUCCEEDED`
  - `agent_result = SUCCESS`
  - `verification_result = SUCCESS`
  - cleanup `SUCCESS`, `remaining_sandboxes = 0`, `verified = true`
  - sandbox `31cc0f08b75d46ae9474520f83061187`, template `tpl-04b27f5683fa4e1380a58122`
  - patch contains `hello factory`
  - `cubemastercli ls` SANDBOX_COUNT 0; `/v2/sandboxes` `[]`

## Configuration

`run/factory.toml`:
- `sandbox.provider = "cubesandbox"`
- `cube.api_url = "http://127.0.0.1:3000"`
- `cube.template_id = "tpl-04b27f5683fa4e1380a58122"`
- `cube.proxy_node_ip = "192.168.5.1"`, `proxy_port_http = 443`, `proxy_scheme = "https"`
- `temporal.host_port = "127.0.0.1:7233"`
- `repositories.local_paths = ["$ESF_REPO/testdata/e2e-repo-work"]`

## DNS

`cube-sandbox-dns.service` runs `/usr/local/bin/cube-dns-route.sh` via a
systemd drop-in. It writes `/etc/dnsmasq.d/cube.conf`:

```text
server=/cube.app/127.0.0.54#53
```

restarts dnsmasq, and verifies `cube.app`. The unit is **active**, public DNS
inside the VM is unaffected, and `getent hosts cube.app` returns `192.168.5.1`.
The macOS host does **not** resolve `cube.app` to the VM (it sees the public
address). Evidence: `logs/m2-dns-unit.log`.

## Caveats

- The ESF run uses a **minimal Python/envd template**, not ESF's qualified
  Cube template. A5 is blocked on arm64 support in
  `deploy/cube/Dockerfile` and the missing arm64 agent inventory.
- `cube-sandbox-dns.service` is active via the dnsmasq wrapper; the original
  NetworkManager-based script remains unsupported on this VM.
- `/data/cubelet` is a loop-mounted XFS image on the ext4 Docker data disk,
  not a dedicated block device.
- KVM is nested inside Apple Virtualization.framework; it works, but is a
  single-node, snapshot-restore path, not a production HA validation.
- Cube v0.7.3 was chosen to match ESF's pin; Cube v0.8.0 exists upstream.
- The ESF conformance agent is deterministic, not an LLM; the run proves the
  factory/sandbox plumbing, not model-backed coding.
- `cube-agent-spike` now runs with the arm64 OpenCode 2.5.1 binary, but it is a
  binary/version smoke: all three model endpoints returned `http=000`, so no
  model-backed coding occurred. Public GitHub/npm egress returned 200.
- A5’s literal “attempt the arm64 build” step was deferred; the blocker is
  established from the four source gates and the missing arm64 inventory.
- Egress was open and the agent ran as root; `EgressVerified` stayed `Unknown`.
- `run.json` reports 16 behavior-scanned lines while
  `hardening/behavior.json` reports 3. This is **by design**:
  `mergeThreatReports` sums the agent-output scan (3) and the patch scan (13,
  also visible in `patch-scan.json`). Not a bug; no upstream issue.
- The worker was stopped after the run. Temporal and Cube are left running.
- One unrelated untracked directory remains in the ESF repo:
  `internal/controlplane/` (old `node_modules`).

## M1 hardening pass (2026-12-11)

- **Reboot test was red twice.** After `colima restart`, the control target
  stayed active but `cubelet`, `coredns`, `cube-proxy`, `mysql`, `minio` were
  inactive, template listing failed (MySQL down), and `cube.app` did not
  resolve. Journals showed the units started, then were stopped during the
  Colima/Docker boot cycle; the target did not restart them.
- **Fix:** `/usr/local/bin/cube-sandbox-reconcile.sh` plus
  `cube-sandbox-reconcile.service` and `.timer` (OnBootSec=45s). The script
  waits for Docker, then starts MySQL/Redis/MinIO, CoreDNS, CubeProxy, CubeOps/
  API/Master/TemplateCenter, Cubelet, and egress units.
- **Third restart is green:** all eight units active, API healthy, the Python
  template preserved, `cube.app` → 192.168.5.1, and `cube-smoke` passes.
  Evidence: `logs/m1-final-state.log`, `logs/m1-reboot-smoke.log` (the earlier
  `m1-reboot.log` was weak and is superseded).
- **Agent-spike PASS (binary/version smoke):** pushed arm64 OpenCode v2.5.1
  into a Cube sandbox (255.4 MiB at 17.1 MiB/s), ran `opencode v2.5.1`, and
  confirmed public egress (GitHub/npm 200). All three model endpoints returned
  `http=000`, so no model-backed coding occurred; no leak line is in that log,
  an intermediate snapshot at 21:02 showed `SANDBOX_COUNT 1`, and the final
  count was 0 by 21:03. Evidence: `logs/m1-agent-spike.log`.
- **Template cleanup:** only `local-python-envd` remains
  (`tpl-04b27f5683fa4e1380a58122`); `cube-smoke` still passes.
  Evidence: `logs/m1-final-state.log` (the earlier cleanup log was stale).
- The reconcile timer remains a workaround for the Colima boot/Docker ordering;
  the individual Cube service units are `disabled`, but
  `cube-sandbox-control.target` and `cube-sandbox-reconcile.timer` are enabled.
  Persistence depends on the timer firing; if it fails, nothing restarts the
  stack.

## M2 hardening pass (2026-12-11)

- **M2.1 DNS fixed:** `cube-sandbox-dns.service` now runs a wrapper
  (`/usr/local/bin/cube-dns-route.sh`) via a systemd drop-in. It writes
  `/etc/dnsmasq.d/cube.conf` (`server=/cube.app/127.0.0.54#53`), restarts
  dnsmasq, and verifies `cube.app` resolves. Unit is **active**, public DNS
  still works, and the reconciler starts it after CoreDNS.
  Evidence: `logs/m2-dns-unit.log`.
- **M2.2 XFS quota fixed:** the existing XFS image refused `prjquota`; a fresh
  51 G XFS image accepted it. Data was copied with `rsync -aHAX`, the old image
  kept as `cubelet-xfs.img.pre-quota`, and fstab updated to
  `loop,noatime,prjquota,x-systemd.requires-mounts-for=/mnt/lima-colima`.
  Project 42 is limited to 45 G. Evidence: `logs/m2-xfs-quota-migrated.log`,
  `logs/m2-quota-smoke.log`.
- **Clean-boot verification:** after a full Colima restart the fstab mount came
  back with `prjquota`, all Cube units were active, DNS resolved, API auth was
  401/200, templates were preserved, and `cube-smoke` passed.
- One restart attempt orphaned a VZ process and left the EFI variable store
  locked; killing the orphaned `Virtualization.VirtualMachine` process and
  restarting Colima recovered cleanly. This is a Colima/VZ operational risk, not
  a Cube issue.
- Persistence still depends on `cube-sandbox-reconcile.timer`; individual Cube
  service units are `disabled`, while the target and timer are enabled.

## M3 security pass (2026-12-11)

- **Cube API key auth enabled.** A random `CUBE_API_KEY` was added to
  `/usr/local/services/cubetoolbox/.one-click.env` (mode 600) and `cube-api`
  restarted. Verification:
  - `GET /v2/sandboxes` without a key → **401**
  - with `X-API-Key` → **200**
  - `GET /health` remains **200**
- **ESF config uses the key:** `run/factory.toml` now carries `api_key` and is
  mode 600. `factory doctor` passes all four checks:
  `configuration`, `sandbox_provider`, `cube_reachable`, `temporal_reachable`.
- **Authenticated ESF run:** `m3-conformance-1` → `SUCCEEDED`, `SUCCESS`,
  verification `SUCCESS`, cleanup 0, patch `hello factory`. Cube sandboxes 0.
- **Remaining security gaps (not fixed):**
  - Egress is still acknowledged open; the conformance harness is unmanaged, so
    setting `acknowledge_open_egress = false` without an egress-managed harness
    would not actually enforce denial.
  - The template still runs as root; `require_non_root` remains false.
  - Credential injection (`cube_egress`) belongs to the OpenCode/harness path
    and was not exercised.
- Temporal had to be recreated after the Colima restart; doctor then passed.
  This is a dev-stack restart, not a Cube issue.

## Final post-migration run (2026-12-11)

- `final-conformance-1` on the migrated `prjquota` volume:
  `factory_result=SUCCEEDED`, `agent_result=SUCCESS`,
  `verification_result=SUCCESS`, cleanup `remaining_sandboxes=0`,
  `verified=true`; sandbox `316ef4d5…`; patch `hello factory`.
- Cube API auth remained enforced (401 without key, 200 with key); templates
  preserved; `SANDBOX_COUNT 0`; worker stopped.
- Evidence: `logs/final-run.log`, `logs/m2-final-smoke.log`,
  `run/data/runs/final-conformance-1/`.

## M4 upstream follow-ups

- **Filed:** arm64 Cube template issue
  https://github.com/pratik-saptarshi/esf/issues/33 — four `TARGETARCH=amd64`
  gates, x64-only OpenCode pin, and missing arm64 inventory.
- **Withdrawn:** the behavior scan-count “discrepancy” is by design. The judge
  and source agree: `mergeThreatReports` sums the 3-line agent scan and the
  13-line patch scan to 16. No issue.
- `UPSTREAM-FOLLOWUPS.md` records the filed arm64 issue and the withdrawn
  behavior item.

## Independent review

- Reviewer #1 (A0–A3): **PASS**, with strong KVM evidence (`kvm-vm`,
  `kvm-vcpu`, VGIC fds), and warnings about label-scoped cleanup sweeping
  concurrent sandboxes and DNS blocking domain-based access.
- Reviewer A (M1): **PASS** for M1.1 (timer-dependent), M1.2 (binary/version
  smoke only), and M1.3 (end-state correct; original cleanup log was stale).
  It flagged the weak `m1-reboot.log`, the stale cleanup log, the hidden DNS
  failure state, and the disabled-unit/timer dependency. The first three are
  corrected by `m1-final-state.log`, the M2 DNS wrapper, and the M2 section;
  the timer dependency remains a documented workaround.
- Reviewer B (M2–M3): **PASS** for M2.1 and M3. It correctly rejected the first
  M2.2 diagnosis: the initial quota test never unmounted, so `ENOSYS` was not
  evidence of an unsupported kernel. That finding led to the fresh-XFS migration
  and a clean `prjquota` mount. Its DNS contradiction and “fstab not verified”
  flags are resolved by the active DNS wrapper and the clean-boot prjquota
  mount.
- **Independent judge (separate model-backed reviewer): PASS for the local spike**, high
  confidence on live state, storage quota, API auth, doctor, git, and both
  conformance runs; medium confidence on second-hand KVM-fd claims. It required
  five corrections, all applied: behavior-count explanation, SPEC status/gate,
  “disabled units” precision, arm64 disposition (#33 filed), and agent-spike
  leak qualification.
- Reviewer #2 (A4–A6): **PASS** for A4 (reran `cube-smoke` and `cube-netprobe`),
  A5 (blocked by four `TARGETARCH=amd64` gates and missing arm64 inventory), and
  A6 (independently confirmed the `cubesandbox` run, patch, verification,
  cleanup, leak checks, and KVM fd evidence). It flagged the A4 `agent-spike`
  gap, the A5 unexecuted build attempt, the earlier wrong log citation, and the
  DNS/egress/root/minimal-template limitations listed above.
