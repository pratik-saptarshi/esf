# macOS + Colima CubeSandbox runbook

This is the reconciliation runbook for a local ESF-on-Cube spike on macOS. It
targets CubeSandbox **0.7.3 arm64** and the ESF `cubesandbox` provider.

Paths below assume the repository is at `$HOME/Git-SCM/esf` and local artifacts
are kept under `$HOME/Build/esf-cube-kvm`. Adjust both, and never commit the
resulting config or keys.

## 1. Host and Colima

Requirements:

- Apple Silicon M3 or newer, macOS 15+, Xcode command line tools.
- Colima 0.10+ (Lima 2.x), Docker CLI, `rsync`, Go 1.27.4.
- 8+ CPUs, 32 GiB RAM, ~100 GiB for Colima's data disk.

```sh
colima start --vm-type vz --nested-virtualization --cpu 8 --memory 32 --disk 100
colima status
```

If an existing profile has different settings, stop it, edit
`$HOME/.colima/default/colima.yaml`, and start again. `nestedVirtualization:
true`, `vmType: vz`, and an M3+ host are required for `/dev/kvm`.

Verify inside the VM:

```sh
colima ssh -- ls -l /dev/kvm
colima ssh -- dmesg | grep -i kvm | tail -5
```

Expected: the device exists and the kernel logs KVM/GIC initialization. If it
does not, stop here; the rest of this runbook cannot work.

## 2. XFS storage for Cubelet

Cubelet needs XFS for copy-on-write snapshots. Use a fresh image: an image that
was previously mounted without quota may refuse `prjquota`.

```sh
colima ssh -- sudo apt-get update
colima ssh -- sudo apt-get install -y xfsprogs
colima ssh -- sudo truncate -s 51G /mnt/lima-colima/cubelet-xfs.img
colima ssh -- sudo mkfs.xfs -f -m reflink=1 /mnt/lima-colima/cubelet-xfs.img
colima ssh -- sudo mkdir -p /data/cubelet
```

Add this fstab entry inside the VM:

```text
/mnt/lima-colima/cubelet-xfs.img /data/cubelet xfs loop,noatime,prjquota,x-systemd.requires-mounts-for=/mnt/lima-colima 0 0
```

Then:

```sh
colima ssh -- sudo systemctl daemon-reload
colima ssh -- sudo mount -a
colima ssh -- findmnt -no SOURCE,TARGET,FSTYPE,OPTIONS /data/cubelet
```

Expected: `xfs` and `prjquota`. Set the project limit after the first mount:

```sh
colima ssh -- sudo xfs_quota -x \
  -c 'project -s -p /data/cubelet 42' \
  -c 'limit -p bhard=45g 42' /data/cubelet
colima ssh -- sudo xfs_quota -x -c 'report -p' /data/cubelet
```

The `x-systemd.requires-mounts-for=/mnt/lima-colima` option is load-bearing:
without it the loop mount can race the Colima data disk at boot.

## 3. Install CubeSandbox 0.7.3 arm64

Download the arm64 one-click bundle from the CubeSandbox v0.7.3 release, verify
it against the release checksums, and install as root:

```sh
cd /tmp
curl -fLO https://github.com/TencentCloud/CubeSandbox/releases/download/v0.7.3/cube-sandbox-one-click-v0.7.3-arm64.tar.gz
# verify the sha256 against the release asset before extracting
tar -xzf cube-sandbox-one-click-v0.7.3-arm64.tar.gz
cd cube-sandbox-one-click-v0.7.3-arm64
```

Choose a sandbox CIDR that does not overlap the VM's interfaces, routes, or
resolver. For a Colima VM on `192.168.5.0/24`, `10.100.0.0/18` works:

```sh
sudo CUBE_SANDBOX_NETWORK_CIDR=10.100.0.0/18 ./install.sh
```

The installer may report a failed `cube-sandbox-dns.service` on this VM because
Ubuntu has neither `resolvectl` nor NetworkManager. Continue, then apply the
DNS wrapper in section 4.

Verify:

```sh
colima ssh -- sudo systemctl is-active cube-sandbox-control.target
colima ssh -- curl -sS http://127.0.0.1:3000/health
```

## 4. DNS for `*.cube.app`

Inside the VM, replace the failed DNS unit with a wrapper that installs a
dnsmasq route to CoreDNS:

```sh
sudo tee /usr/local/bin/cube-dns-route.sh >/dev/null <<'EOF'
#!/bin/bash
set -eu
cat > /etc/dnsmasq.d/cube.conf <<'CONF'
server=/cube.app/127.0.0.54#53
CONF
systemctl restart dnsmasq
for i in $(seq 1 30); do
  getent hosts cube.app >/dev/null 2>&1 && exit 0
  sleep 1
done
exit 1
EOF
sudo chmod 755 /usr/local/bin/cube-dns-route.sh
sudo mkdir -p /etc/systemd/system/cube-sandbox-dns.service.d
sudo tee /etc/systemd/system/cube-sandbox-dns.service.d/override.conf >/dev/null <<'EOF'
[Service]
ExecStart=
ExecStart=/usr/local/bin/cube-dns-route.sh
RemainAfterExit=yes
EOF
sudo systemctl daemon-reload
sudo systemctl restart cube-sandbox-dns.service
```

Expected: the unit is active, `getent hosts cube.app` returns `192.168.5.1`,
and public DNS still resolves. The macOS host itself does not resolve
`cube.app` to the VM; all evaluation runs inside the VM.

## 5. Boot reconciliation

Colima's restart cycle can stop the Cube units after the control target
starts. Install a timer that waits for Docker, then starts the units in order:

```sh
sudo tee /usr/local/bin/cube-sandbox-reconcile.sh >/dev/null <<'EOF'
#!/bin/bash
set -u
for i in $(seq 1 90); do
  docker info >/dev/null 2>&1 && break
  sleep 2
done
systemctl start cube-sandbox-mysql cube-sandbox-redis cube-sandbox-minio
systemctl start cube-sandbox-coredns cube-sandbox-cube-proxy
systemctl start cube-sandbox-cubeops cube-sandbox-cube-api cube-sandbox-cubemaster cube-sandbox-cube-templatecenter
systemctl start cube-sandbox-cubelet
systemctl start cube-sandbox-cube-egress-net cube-sandbox-cube-egress
systemctl start cube-sandbox-dns.service
EOF
sudo chmod 755 /usr/local/bin/cube-sandbox-reconcile.sh
```

Create `cube-sandbox-reconcile.service` (`Type=oneshot`, `RemainAfterExit=yes`,
runs the script) and a matching `.timer` with `OnBootSec=45s` and
`WantedBy=timers.target`; enable the timer. See the test-drive spec for the
acceptance gate.

## 6. Cube API key

Enable Cube's built-in key auth before exposing the API to any local tool:

```sh
sudo sh -c '
  key=$(openssl rand -hex 24)
  echo "CUBE_API_KEY=$key" >> /usr/local/services/cubetoolbox/.one-click.env
  chmod 600 /usr/local/services/cubetoolbox/.one-click.env
'
sudo systemctl restart cube-sandbox-cube-api
```

Expected: `/v2/sandboxes` returns 401 without the key and 200 with
`X-API-Key`. Do not print or commit the key.

## 7. envd and an arm64 template

ESF's provider talks to envd on port 49983. Cube's bundled `cubemastercli` on
this release has no embedded envd, so build the pinned e2b envd for arm64 and
inject it:

```sh
# From a checkout of e2b-dev/infra at commit
# b8ca332f435370397bf42be614b2a5b620d65d39:
cd packages/envd
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
  go build -trimpath -ldflags '-X=main.commitSHA=b8ca332f -s -w' \
  -o "$HOME/Build/esf-cube-kvm/bin/envd" .
```

Create the template with a long-lived command. The default `bash` exits, which
makes sandbox restore fail at `/proc/<pid>/ns/mnt`:

```sh
sudo cubemastercli tpl create-from-image \
  --image docker.io/library/python:3.12 \
  --alias local-python-envd \
  --writable-layer-size 2G \
  --with-cube-ca=false \
  --cmd /bin/sleep --arg infinity \
  --enable-inject-envd \
  --envd-path "$HOME/Build/esf-cube-kvm/bin/envd" \
  --expose-port 49983 --expose-port 49999 --probe 49983
```

Wait for `READY` and record the template ID. Without envd and the two exposed
ports, the Cube proxy returns 502 on command execution.

## 8. ESF configuration

Create a local `factory.toml` (mode 600) with:

- `[sandbox] provider = "cubesandbox"`
- `[cube] api_url`, `template_id`, `api_key`
- `proxy_node_ip = "192.168.5.1"`, `proxy_port_http = 443`,
  `proxy_scheme = "https"` for a non-loopback proxy
- `[temporal] host_port = "127.0.0.1:7233"`
- `[repositories] local_paths = ["<fixture checkout>"]`
- `[hardening] acknowledge_open_egress = true` for the conformance fixture

`factory doctor --config <path> --output json` must report configuration,
sandbox provider, Cube, and Temporal all `ok`.

## 9. Eval gates

Run the eval script inside the VM after setup:

```sh
colima ssh -- sudo env \
  CUBE_TEMPLATE_ID=<template-id> \
  CUBE_API_KEY_FILE=/usr/local/services/cubetoolbox/.one-click.env \
  FACTORY_BIN=$HOME/Build/esf-cube-kvm/bin/factory-linux-arm64 \
  FACTORY_CONFIG=$HOME/Build/esf-cube-kvm/run/factory.toml \
  CUBE_SMOKE_BIN=$HOME/Build/esf-cube-kvm/bin/cube-smoke \
  bash "$HOME/Git-SCM/esf/scripts/local/eval-cube.sh"
```

The script checks health, auth, template READY, sandbox count, a smoke
round-trip, and `factory doctor`. A failure stops the test drive.

## 10. Failure catalog

| Symptom | Cause | Fix |
| --- | --- | --- |
| Installer aborts on CIDR conflict | default `192.168.0.0/18` overlaps VM | set a free `CUBE_SANDBOX_NETWORK_CIDR` |
| `cube-sandbox-dns.service` fails | no `resolvectl`/NetworkManager | use the dnsmasq wrapper |
| Create sandbox 500, `/proc/.../ns/mnt` missing | template command exited | use `/bin/sleep infinity` |
| Proxy 502 on exec | no envd or ports not exposed | inject envd, expose 49983/49999 |
| `xfs_quota` `Function not implemented` | mount is `noquota` | mount a fresh image with `prjquota` |
| fstab mount fails at boot | loop image races Colima data disk | add `x-systemd.requires-mounts-for=/mnt/lima-colima` |
| `colima start` says EFI variable store in use | orphaned VZ process | kill the orphaned `Virtualization.VirtualMachine`, remove stale pid/sock, retry |
| Temporal doctor fails after restart | dev stack stopped with the VM | `make temporal-up` |

## 11. Rollback

```sh
colima ssh -- sudo /tmp/cube-sandbox-one-click-v0.7.3-arm64/down.sh
colima ssh -- sudo umount /data/cubelet
# remove the fstab line and the Cube units, then:
colima delete            # destructive: removes the VM and all local Cube data
```

## 12. Security posture

This runbook is for a trusted local spike. It does **not** close egress, run the
agent as non-root, inject credentials through CubeEgress, or qualify ESF's
arm64 template. Treat it as a plumbing test, not an isolation proof.
