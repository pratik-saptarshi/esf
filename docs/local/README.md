# Local macOS + Colima CubeSandbox test drive

Status: experimental local path, not a supported production deployment.

This directory reconciles a working macOS/Colima CubeSandbox setup with the
repository's operator model. It is deliberately **eval-first**: every stage has
a command, an expected result, and a stop condition. The goal is to make the
next Mac test-drive surface risks and problems early, not to produce a happy-path
demo.

Use it when all of these are true:

- Apple Silicon Mac with Virtualization.framework nested virtualization
  (M3 or newer for `vm-type=vz`), macOS 15 or newer.
- Colima 0.10+ with Lima 2.x.
- At least 8 CPUs, 32 GiB RAM, and ~100 GiB free for the VM data disk.
- The target is a local integration spike against CubeSandbox 0.7.3 arm64.

## What this is not

- Not ESF's qualified Cube template. The arm64 template is source-gated to
  `TARGETARCH=amd64`; a minimal `python:3.12` + envd template is used instead.
- Not a model-backed coding run. The conformance harness is a deterministic
  shell script; model endpoints are tested for reachability only.
- Not a security boundary. The sandbox runs as root and egress is open unless
  the operator applies the hardening follow-ups.
- Not HA. It is one nested-KVM node with loop-mounted XFS on the Colima data
  disk.

## Order

1. `scripts/local/preflight-macos-colima.sh` — read-only host/VM preflight.
2. [macos-colima-cube.md](macos-colima-cube.md) — install and reconcile.
3. `scripts/local/eval-cube.sh` — eval-first gates after setup.
4. [reconciliation-spec.md](reconciliation-spec.md) — spec IDs, failure
   injection, risk register, and go/no-go criteria.

Record results in a local copy of the evidence table in the spec. Do not commit
credentials, API keys, logs, or run artifacts.

## Files

- [macos-colima-cube.md](macos-colima-cube.md) — runbook.
- [reconciliation-spec.md](reconciliation-spec.md) — acceptance spec and risks.
- `../../scripts/local/preflight-macos-colima.sh` — read-only preflight.
- `../../scripts/local/eval-cube.sh` — evaluation matrix runner.
