# ESF + CubeSandbox on KVM inside Colima — spike spec

Status: M1/M2.1/M3 complete; M2.2 XFS quota fixed; A5 arm64 template blocked; M4 arm64 issue filed (#33), behavior item withdrawn
Date: 2026-12-07
Repo: `$ESF_REPO` (develop @ 85a6f67)
Runtime: Colima VM (Ubuntu 24.04.4 aarch64), nested KVM present

## Goal

Run CubeSandbox inside the existing Colima VM on arm64, prove a real microVM
lifecycle through KVM, then validate ESF's Cube tools. A full ESF factory run
with the Cube provider is conditional on an arm64 template.

## Constraints

- All writes stay in the Colima VM or `$CUBE_WORK/`.
- No tracked ESF source changes without a separate task.
- Every milestone has an eval gate: red before, green after.
- Independent validator at A3 and A5.
- Cube version preference: ESF pins 0.7.3; use 0.7.3 arm64 assets if they exist,
  otherwise use the latest arm64 release and record the delta.

## Milestones

### A0 — Baseline
- Record `/dev/kvm`, kvm dmesg, CPU/mem/disk, ports 3000/3001, absence of Cube.
- Gate: `/dev/kvm` present and readable; no Cube binaries/services.

### A1 — XFS for `/data/cubelet`
- Install `xfsprogs`; create a sparse XFS image on `/mnt/lima-colima`; mount at
  `/data/cubelet`.
- Gate: `xfs_info` reports reflink enabled, the mount reports `prjquota`, and
  the 51 G image leaves ~49 G free with a 45 G project hard limit.

### A2 — Cube ARM64 install
- Download the arm64 one-click bundle, verify checksum, run `install.sh`.
- Gate: Cube services active; MySQL/Redis healthy; E2B API on :3000 answers.

### A3 — KVM proof
- Create a sandbox, run `uname -m`, destroy it, check for leaks.
- Gate: created/executed/destroyed, `aarch64`, zero leaked sandboxes.
- Independent validator #1.

### A4 — ESF Cube tools
- Build linux/arm64 `cube-smoke`, `cube-netprobe`, `cube-agent-spike`; set env.
- Gate: `cube-smoke` and `cube-netprobe` pass; `cube-agent-spike` deferred
  (no linux/arm64 OpenCode binary to push).

### A5 — ESF arm64 template
- Inspect `deploy/cube/Dockerfile` and the arm64 inventory; record the blocker.
- Gate: documented decision + source-gate evidence. Build attempt deferred.
- Independent validator #2.

### A6 — Factory run (conditional)
- Configure `[sandbox] provider = "cubesandbox"`, run conformance.
- Gate: run.json SUCCEEDED with Cube provider, cleanup verified.

## Evidence

- `$CUBE_WORK/EVIDENCE.md`
- `$CUBE_WORK/logs/`
