## Summary

Make macOS on Apple Silicon a supported **development and client host**, with a
documented execution model, rather than an incidental "the Go code happens to
build" path. Sandbox workloads still run in a Linux environment (a Linux host or
a Linux VM such as Colima); native macOS sandboxing is not claimed.

## Verified current state

- Provider set is exactly `cubesandbox` (default), `podman`, and `auto`
  (`internal/factory/config.go`).
- The podman provider exists for hosts without `/dev/kvm`
  (`internal/sandbox/podman/config.go`) and uses `podman run --rm --rootfs`.
- CI already has a macOS arm64 job: `macos` on `macos-15`, Go 1.27.4, which
  runs `go test -race ./...` and builds `bin/factory`
  (`.github/workflows/ci.yml`). It does **not** run `go vet` or a gofmt check.
- Local verification on darwin/arm64 with Go 1.27.5: the Go suite, race suite,
  and `go vet ./...` pass.
- A local `cubesandbox` conformance run reached `factory_result=SUCCEEDED`,
  `agent_result=SUCCESS`, `verification_result=SUCCESS`, cleanup 0. That used a
  minimal `python:3.12` + envd template and the deterministic conformance
  harness — not ESF's qualified arm64 template and not model-backed coding.
- A separate local podman-provider conformance run also reached `SUCCEEDED`
  with cleanup 0; it is not yet captured as a repo artifact.
- The arm64 Cube template is still gated to `TARGETARCH=amd64` (#33).

## Workstreams

- [ ] **CI**: add `go vet ./...` (and a no-diff gofmt check) to the existing
  macOS arm64 job; keep the existing race/build steps.
- [ ] **Portability inventory**: make each host-side script either work on
  Darwin or print an explicit skip, and record the policy. Known items:
  - `scripts/benchmark-factory.py` reads `/proc/<pid>/status`.
  - `scripts/install-agents.sh` and `scripts/unreal-demo.sh` use `sha256sum`.
  - `scripts/podman-e2e.sh` assumes Linux storage paths and `/tmp` tmpfs.
  - `scripts/release.sh` uses GNU tar flags; verify BSD tar.
  - `make lint` requires `shellcheck`, which is not installed by default.
- [ ] **Execution model**: document that ESF tests/builds run natively on
  macOS, while podman/Cube sandboxes run in a Linux host or Linux VM. The
  podman host check should probe the podman service OS and rootfs visibility
  (for example `podman info` Host.OS and a test extraction), not `GOOS`.
- [ ] **arm64 template**: unblock #33 (arm64 agent inventory, runner checksums,
  per-arch Dockerfile stages, READY template digest). Keep it a separate
  dependency.
- [ ] **Docs**: merge #34 as the canonical macOS/Colima runbook; add a support
  matrix to `README.md` and `docs/development.md`.
- [ ] **Release inventory**: decide whether arm64 artifacts ship or are
  explicitly local-only; update inventory/SBOM/checksums only if they ship.

## Acceptance criteria

1. The existing macOS arm64 CI job runs `go test -race ./...`, `go vet ./...`,
   a no-diff gofmt check, and the factory build; all green.
2. A documented smoke on this host model passes:
   - podman provider in a Linux VM: `factory doctor` plus create → exec →
     destroy, cleanup 0;
   - cubesandbox provider with nested KVM: `factory doctor` plus
     `cube-smoke`/conformance, cleanup 0.
3. The arm64 Cube template is qualified and recorded (#33); the umbrella is
   done only when that lands.
4. #34 is merged and a second Mac records the L1–L10 eval table, including a
   Colima restart and a sandbox round-trip.
5. Every host-side script in the portability inventory either passes a Darwin
   check or prints a named skip; the inventory and policy are committed.

## Non-goals

- Native macOS sandboxing or isolation.
- Production or HA deployment on macOS.
- Claiming an isolation bound beyond the sandbox provider (open egress, root
  agent).
- Model-backed coding runs on arm64 without credentials.

## References

- #33 arm64 Cube template is gated to `TARGETARCH=amd64`
- #34 local macOS + Colima Cube test-drive docs and eval gates
- #22 auto-mode probing blocks submission-only hosts
- #23 sandbox template defaults to the Cube template ID
- #24 half-set `[cube]` bypasses auto validation
- #27 structured doctor omits `sandbox_provider` for invalid configs

— Terminator3000-DarkCrouton
