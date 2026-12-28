# Sandbox isolation and virtualization research

Records from two local setups of ESF on an Apple Silicon Mac, using a Linux VM
(Colima) as the substrate. They are dated 2026-12-07 to 2026-12-11 and describe
the machine as it was then.

| Folder | Sandbox provider | Isolation boundary | Outcome recorded |
| --- | --- | --- | --- |
| [local-setup](local-setup/EVIDENCE.md) | Podman, rootless, inside the VM | Container | Conformance run succeeded |
| [cube-kvm](cube-kvm/EVIDENCE.md) | CubeSandbox 0.7.3 arm64, inside the VM | KVM microVM (nested) | Conformance run succeeded with a minimal template; ESF's arm64 template is blocked (#33) |

The portable runbook that came out of the second spike is
[macOS + Colima + Cube](../local/macos-colima-cube.md).

## What these runs do and do not show

- The agent in every conformance run was a deterministic script. The runs prove
  sandbox lifecycle, patch extraction, verification and cleanup, not
  model-backed coding.
- Egress was open and the sandboxed agent ran as root.
- The Cube template was a minimal Python and envd image, not ESF's qualified one.
- This is a single-node local path, not a production or high-availability check.

## Open items

- arm64 Cube template: #33.
- Egress enforcement, non-root execution and credential injection.
- The Cube stack depends on a reconcile timer to come back after a VM restart.
- macOS arm64 as a supported development host:
  [draft task](cube-kvm/TASK-macos-arm64.md).

## Reading the records

`SPEC.md` states the milestones and gates, `EVIDENCE.md` the results,
`RUNBOOK.md` the commands, `logs/` the raw output and `run/data/` the factory's
own run records.

The copies here are edited in these ways. Local paths are replaced with `$HOME`,
`$ESF_REPO`, `$CUBE_WORK` and `$LOCAL_WORK`; the VM user name, reviewer model
names and the API key are replaced; lock files are left out. Binaries, the
upstream envd source archive and the agent package are not included. The spike
tools are in [`tools/`](../../tools).
