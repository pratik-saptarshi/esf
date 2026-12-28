# ESF local setup — evidence

Date: 2026-12-07
Repo: `$ESF_REPO`
Branch: `develop`, HEAD `85a6f67`
Runtime: Colima (Ubuntu 24.04.4, aarch64, 8 CPU, 32 GiB, 100 GiB)
Spec: `SPEC.md`

## Milestones

| Milestone | Result | Evidence |
| --- | --- | --- |
| M1 — build + Go gates | PASS | `logs/m1-build.log`, `logs/m1-test.log`, `logs/m1-vet.log`, `logs/m1-doctor-baseline.log` |
| M2 — Temporal | PASS | `logs/m2-temporal-up.log`, `logs/m2-temporal-status.log`, `logs/m2-temporal-hello.log` |
| M3 — podman in Colima | PASS | `logs/m3-podman-install.log`, `logs/m3-rootfs-smoke.log` |
| M4 — sandbox template | PASS | `logs/m4-template-build.log` |
| M5 — conformance run | PASS | `logs/m5-worker.log`, `logs/m5-run.log`, `run/data/runs/local-conformance-1/` |
| M6 — re-verification | PASS | `logs/m6-test.log`, `logs/m6-vet.log` |

## Key results

- `go test ./internal/... ./cmd/... -count=1` → all packages `ok`.
- `go vet ./...` → exit 0, no output.
- `gofmt -l cmd internal` → empty.
- Temporal: `factory-temporal` and `factory-temporal-postgresql` healthy; gRPC `127.0.0.1:7233`; UI `8233` returns HTTP 200.
- `TestTemporalHelloWorkflow` → PASS (`hello factory`).
- Podman in Colima: 4.9.3, rootless, `run --rootfs` works (logged: `podman=4.9.3`, `rootfs-ok`), `alpine` reports `aarch64`.
- Template: `localhost/esf-template:debian13-node24`, arm64, 460 MB; smoke gate PASS.
- Conformance run `local-conformance-1`:
  - `factory_result = SUCCEEDED`
  - `agent_result = SUCCESS`
  - `verification_result = SUCCESS`
  - cleanup `SUCCESS`, `remaining_sandboxes = 0`, `verified = true`
  - patch contains `hello factory`
  - verification: `build` exit 0 (`build ok`), `unit-tests` exit 0 (`tests passed`), `passed=true`
  - `factory sandboxes` → `No live sandboxes.`
  - `podman ps -a` → no ESF containers
  - `factory doctor` checks: `configuration=ok`, `sandbox_provider=ok`, `podman_reachable=ok`, `temporal_reachable=ok`
  - patch changes only `greeting.py`; the fixture's `test_greeting.py` is already the expected post-change gate, so no test edit is required by the conformance agent

## Configuration

`run/factory.toml`:
- `sandbox.provider = "podman"`
- `podman.image = "localhost/esf-template:debian13-node24"`
- `podman.storage_root = "/home/user.guest/.esf-podman/storage"`
- `podman.run_root = "/home/user.guest/.esf-podman/runroot"`
- `podman.state_dir = "/home/user.guest/.esf-podman/state"`
- `temporal.host_port = "127.0.0.1:7233"`
- `storage.data_dir = "$LOCAL_WORK/run/data"`
- `repositories.local_paths = ["$ESF_REPO/testdata/e2e-repo-work"]`

## Caveats

- CubeSandbox is not used: the Colima VM has no `/dev/kvm`.
- The conformance harness is unmanaged; `EgressVerified` is `Unknown / ProbeInconclusive` with `expect_deny=false`. This is expected for the credential-free conformance fixture, not a verification failure.
- Podman is rootless with `--cgroup-manager=cgroupfs`; the provider's explicit storage/runroot avoids the default state.
- One untracked directory remains in the repo: `internal/controlplane/` (old frontend `node_modules` left by a previous checkout). It contains no Go packages and was not created by this setup; it was left in place.
- The Temporal dev stack is left running. Stop it with `make temporal-down` in `$ESF_REPO`.
- The factory worker was stopped after the run; restart it with the command in `RUNBOOK.md`.
- The conformance harness is a deterministic 232 ms shell script, not an LLM. The run proves the factory plumbing (sandbox lifecycle, prompt transport, patch extraction, verification, cleanup), not model-backed agent capability.
- The conformance agent ran as uid 0 with acknowledged open egress (`EgressVerified Unknown`); this is the fixture's documented posture, not a production configuration.

## Independent review

- Reviewer #1 (M1/M2): **PASS**, with cosmetic gaps:
  - `m1-vet.log` is empty because vet passes with no output.
  - The old `internal/controlplane/web/node_modules/` is untracked and not ignored.
  - The `namespace listing unavailable` line is a cosmetic Makefile defect: the one-shot namespace container has already exited.
- Reviewer #2 (M3–M5): **PASS** for M3, M4, and M5. Confirmed the arm64 template, run.json verdicts, patch, verification steps, cleanup (`remaining_sandboxes=0`), `factory sandboxes` (none), empty `podman ps -a`, and all four `doctor` checks. It classified `EgressVerified Unknown` as an acknowledged open-egress posture, not a gate failure. Its "EVIDENCE.md absent" and "worker still running" observations were taken before this file was written and before the worker was stopped; both are resolved.
