# Upstream follow-ups

## 1. arm64 ESF Cube template — FILED

- Issue: https://github.com/pratik-saptarshi/esf/issues/33
- Target: `pratik-saptarshi/esf` (can be transferred/upstreamed to `mitkox/esf`)

**Evidence**

- `deploy/cube/Dockerfile` lines 39, 53, 60, 88:
  `RUN test "$TARGETARCH" = amd64`
- Lines 44 and 63 build with `GOARCH=amd64`
- OpenCode pin is `@opencode/cli-linux-x64-baseline`
- `deploy/cube/README.md` says the arm64 agent inventory is missing
- `docs/release-v1.0.0-rc.1.md` lists arm64 template as not built/scanned
- `release/inventory.json` is `linux/amd64`

**Local workaround**

A minimal `python:3.12` + envd arm64 template completed an ESF `cubesandbox`
conformance run (`SUCCEEDED`, cleanup 0). This proves provider plumbing, not the
qualified template.

## 2. Behavior scan count — WITHDRAWN, not a bug

The observed 16 vs 3 is by design:

- `hardening/behavior.json` = 3 lines from the agent-output scan
- `patch-scan.json` = 13 lines from the patch scan
- `run.json` = `mergeThreatReports` sum = 16

No upstream issue should be filed for this.
