# Reconciliation spec: local macOS + Colima CubeSandbox

This spec turns the local spike into a repeatable, eval-first test drive. It is
matched to the runbook in [macos-colima-cube.md](macos-colima-cube.md). Each
requirement has a command, an expected result, and a failure action.

Scope: ESF `cubesandbox` provider against CubeSandbox 0.7.3 arm64 on one
Colima VM. Out of scope: production qualification, multi-node, model-backed
coding, and the arm64 ESF template.

## Requirements

### L1 — Host and VM capability

Command:

```sh
colima status
colima ssh -- uname -m
colima ssh -- ls -l /dev/kvm
```

Expected: Colima running with `vmType=vz`, aarch64 guest, `/dev/kvm` present.
Failure: stop. Nested virtualization is unavailable; do not continue with a
podman-only substitute under this spec.

### L2 — Storage

```sh
colima ssh -- findmnt -no SOURCE,TARGET,FSTYPE,OPTIONS /data/cubelet
colima ssh -- sudo xfs_quota -x -c 'report -p' /data/cubelet
```

Expected: `xfs`, `prjquota`, project 42 with a 45 G hard limit.
Failure: use a fresh XFS image; an image previously mounted without quota can
reject `prjquota`.

### L3 — Cube control plane

```sh
colima ssh -- sudo systemctl is-active cube-sandbox-control.target
colima ssh -- curl -sS http://127.0.0.1:3000/health
```

Expected: target active and `{"status":"ok"}`. Failure: inspect the unit
journal; do not start individual units without recording why.

### L4 — API authentication

```sh
# inside the VM; read the key without printing it
KEY=$(grep '^CUBE_API_KEY=' /usr/local/services/cubetoolbox/.one-click.env | cut -d= -f2)
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:3000/v2/sandboxes
curl -s -o /dev/null -w '%{http_code}\n' -H "X-API-Key: $KEY" http://127.0.0.1:3000/v2/sandboxes
```

Expected: 401 then 200. Failure: stop; an unauthenticated API is not acceptable
even for a local spike.

### L5 — DNS

```sh
colima ssh -- getent hosts cube.app
colima ssh -- getent hosts github.com
```

Expected: `cube.app` resolves to the VM proxy IP (`192.168.5.1` in the
reference setup), public DNS still works. Failure: check
`cube-sandbox-dns.service` and `/etc/dnsmasq.d/cube.conf`.

### L6 — Template

```sh
colima ssh -- cubemastercli tpl list
```

Expected: exactly one READY arm64 template with envd and exposed 49983/49999.
Failure: recreate the template with `--enable-inject-envd --envd-path` and the
long-lived command; a default `bash` exits and breaks restore.

### L7 — Sandbox lifecycle

```sh
colima ssh -- sudo env \
  CUBE_API_KEY_FILE=/usr/local/services/cubetoolbox/.one-click.env \
  CUBE_TEMPLATE_ID=<id> \
  CUBE_PROXY_NODE_IP=192.168.5.1 CUBE_PROXY_PORT_HTTP=443 \
  CUBE_PROXY_SCHEME=https CUBE_API_URL=http://127.0.0.1:3000 \
  CUBE_SMOKE_BIN="$HOME/Build/esf-cube-kvm/bin/cube-smoke" \
  bash "$HOME/Git-SCM/esf/scripts/local/eval-cube.sh"
```

Expected: create, exec `aarch64`, destroy, and zero leaked sandboxes.
Failure: inspect `/data/log/CubeShim/cube-shim-req.log`; do not proceed with a
leaked sandbox.

### L8 — ESF provider

```sh
colima ssh -- sudo env FACTORY_CONFIG=$HOME/Build/esf-cube-kvm/run/factory.toml \
  FACTORY_BIN=$HOME/Build/esf-cube-kvm/bin/factory-linux-arm64 \
  bash scripts/local/eval-cube.sh
```

Expected: `factory doctor` reports configuration, sandbox provider, Cube, and
Temporal `ok`. Then run the conformance task in the runbook and require
`factory_result=SUCCEEDED`, `agent_result=SUCCESS`, and cleanup 0.

### L9 — Boot persistence

Restart Colima, wait for the reconcile timer, then repeat L3–L6 and a smoke.
Expected: fstab mount with `prjquota`, all units active, DNS resolves, auth
still 401/200, templates preserved.

Failure action: inspect `cube-sandbox-reconcile.service`, the fstab mount unit,
and VZ/EFI state. A restart can orphan a VZ process; kill the orphan, remove
stale `ha.pid`/`ha.sock`/`vz.pid`, and retry.

### L10 — Tool binaries

Expected: linux/arm64 `factory`, `cube-smoke`, `cube-netprobe`, `envd`, and the
OpenCode CLI are available. Build them with `GOOS=linux GOARCH=arm64
CGO_ENABLED=0`; do not reuse darwin binaries inside the VM.

## Eval matrix

Run in order; stop at the first failure.

| ID | Gate | Red (expected first) | Green |
| --- | --- | --- | --- |
| E1 | Preflight | missing `/dev/kvm` or Colima | preflight exits 0 |
| E2 | Cube health | connection refused | health 200 |
| E3 | Auth | 200 without key | 401/200 |
| E4 | Template | no READY template | one READY |
| E5 | Sandbox | create 500/502 | `aarch64`, cleanup 0 |
| E6 | ESF | doctor fail | doctor 4/4 |
| E7 | Conformance | no run | SUCCEEDED, cleanup 0 |
| E8 | Reboot | units inactive | all active, smoke passes |

The red column is not a formality: capture it before applying the fix so the
test drive proves the gate is real.

## Failure injection

Run these deliberately on a disposable setup:

1. Submit a template with the default `bash` command and confirm the
   `/proc/.../ns/mnt` failure.
2. Omit `--expose-port 49983` and confirm the proxy 502.
3. Remove the API key and confirm 401.
4. Stop `cube-sandbox-dns.service` and confirm `cube.app` fails while public DNS
   still works.
5. Restart Colima without the reconcile timer and confirm the units stay
   inactive.

Record the red output; that is the evidence the gate protects against.

## Risk register

| ID | Risk | Impact | Mitigation |
| --- | --- | --- | --- |
| R1 | Colima/VZ restart orphans a VM process and locks the EFI store | VM will not start; "EFI variable store already in use" | kill orphan VZ, remove stale pid/sock, retry |
| R2 | Reconcile timer is the only boot recovery | no Cube after reboot if timer fails | monitor timer; enable units or replace with a robust boot unit |
| R3 | Open egress, root agent, unknown egress probe | not an isolation boundary | trusted local only; add egress policy and non-root template |
| R4 | arm64 ESF template is amd64-gated | no qualified template | tracked upstream issue; use minimal Python/envd template |
| R5 | Nested KVM on one node | no HA, vendor-specific behavior | single-node spike only |
| R6 | Loop-mounted XFS on ext4 | durability/capacity risk | keep backup image; prefer a dedicated block device |
| R7 | Cube 0.7.3 pinned vs 0.8.0 | version skew | pin intentionally; re-qualify before upgrade |
| R8 | Temporal dev stack stops with Colima | doctor/conformance fail after reboot | `make temporal-up` before eval |
| R9 | Model endpoints unreachable | no model-backed coding | treat agent-spike as binary/version smoke |
| R10 | Quota limit not empirically exhausted | enforcement unproven at limit | write a disposable over-limit test |

## Go / no-go

Go only if L1–L9 pass and the conformance run is `SUCCEEDED` with cleanup zero.
No-go if any of these are true:

- `/dev/kvm` is absent.
- The API accepts requests without a key.
- A sandbox leaks after failure or destroy.
- The template is not READY or lacks envd/ports.
- The fstab mount or reconcile timer is not proven after a restart.

## Evidence table

Copy this into a local file; do not commit keys, logs, or run artifacts.

| ID | Result | Command/output reference |
| --- | --- | --- |
| L1 |  |  |
| L2 |  |  |
| L3 |  |  |
| L4 |  |  |
| L5 |  |  |
| L6 |  |  |
| L7 |  |  |
| L8 |  |  |
| L9 |  |  |
| L10 |  |  |
