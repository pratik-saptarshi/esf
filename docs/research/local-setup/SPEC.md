# ESF local setup — spec and milestone gates

Status: complete (conformance scope; see EVIDENCE.md)
Owner: maintainer
Created: 2026-12-07
Repo: `$ESF_REPO`

## Goal

Run ESF locally on this Mac with Colima as the Linux substrate:

- Temporal runs in Colima via Docker Compose.
- Podman runs inside the Colima VM.
- The Linux `factory` binary runs inside the Colima VM.
- The credential-free conformance task completes with a verified patch.

CubeSandbox is out of scope: the Colima VM has no `/dev/kvm`.

## Constraints

- Do not change tracked ESF source unless a verified blocker requires it.
- `factory.toml`, `.env`, `bin/`, `.factory/` are gitignored and local-only.
- Do not commit credentials or generated state.
- One heavy job at a time; no concurrent Cargo/Node/Docker heavy work.
- Every milestone has an eval gate that fails before the change and passes after.
- Independent reviewer at the end of M2 and M5.

## Baseline (pre-change)

- ESF clone: branch `pr-18-fix` at `546f0c6`, clean, `origin/develop` at `85a6f67`.
- `go build ./cmd/factory` succeeds; `bin/` is absent.
- `factory doctor` exits 1: CubeSandbox `api_url` and `template_id` required; no `factory.toml`/`.env`.
- Host: Go 1.27.4, Node 26.14.0, Python 3.15.2, uv 0.13.7, podman missing, Temporal CLI missing.
- Colima: Ubuntu 24.04.4 aarch64, 8 CPU, 32 GiB, 100 GiB, virtiofs `$HOME`, no `/dev/kvm`.
- Docker Compose 5.8.1, buildx 0.39.1, Temporal images multi-arch incl. arm64.

## Milestones

### M0 — Preflight and baseline

Gate: baseline commands recorded; repo clean; Colima healthy; no ports 7233/8233 in use.

### M1 — Repo, build, Go gates

Steps: switch to `develop`, fast-forward; `make build`; run unit tests, vet, gofmt.

Acceptance:
- `go test ./internal/... ./cmd/... -count=1` passes.
- `go vet ./...` passes.
- `gofmt -l cmd internal` prints nothing.
- `bin/factory --help` exits 0.

### M2 — Temporal stack

Steps: copy `.env.example` to `.env`, set a random `POSTGRES_PASSWORD`; `make temporal-up`.

Acceptance:
- `make temporal-status` shows healthy Temporal.
- `127.0.0.1:7233` is listening; UI on `8233` responds.
- `make temporal-hello` passes (`hello factory`).
- Reviewer #1 inspects evidence read-only and returns PASS/FAIL.

### M3 — Podman inside Colima

Steps: install podman in the VM via apt; verify rootless/rootful; cross-build linux/arm64 `factory`.

Acceptance:
- `colima ssh -- podman --version` prints 4.9.x.
- `colima ssh -- podman run --rm docker.io/library/alpine:3.20 uname -m` prints `aarch64`.
- Linux factory binary runs `--help` inside the VM.
- A `run --rootfs` smoke against the extracted template rootfs is attempted before M5.

### M4 — Sandbox template

Steps: build `localhost/esf-template:debian13-node24` inside the VM with `templates/podman/build.sh`; run its smoke gate.

Acceptance:
- `podman image inspect` reports arm64.
- `templates/podman/smoke-gate.sh` passes.
- If the pinned base digest is amd64-only or the build is not viable on arm64, record the blocker and choose the smallest safe fallback before M5.

### M5 — Config, worker, conformance run

Steps: create local `factory.toml` with `provider = "podman"`, VM paths, Temporal `127.0.0.1:7233`; start worker inside the VM; run the conformance fixture.

Acceptance:
- `factory doctor` config validation passes; provider is podman.
- Worker log contains `sandbox.provider=podman`.
- `run.json` verdict is `SUCCEEDED` / `SUCCESS`.
- Patch artifact exists.
- `podman ps -a` shows no leaked sandbox containers.
- Reviewer #2 inspects config, logs, run.json, patch, and leak check; returns PASS/FAIL.

### M6 — Final verification

Steps: re-run M1 Go gates; capture evidence in `EVIDENCE.md`; independent review.

Acceptance:
- All gates above pass, or every failure is documented with evidence.
- No tracked source changes.
- Reviewer report is attached to the final summary.

## Evidence paths

- `$LOCAL_WORK/EVIDENCE.md`
- `$LOCAL_WORK/logs/`
- `$LOCAL_WORK/bin/`
