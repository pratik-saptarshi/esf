# ESF + CubeSandbox on KVM (Colima) — runbook

All commands run inside the Colima VM unless stated otherwise.

## Health

```sh
colima ssh -- sudo sh -c '
  ls -l /dev/kvm
  findmnt /data/cubelet
  curl -sS http://127.0.0.1:3000/health
  cubemastercli tpl list
  cubemastercli ls | grep SANDBOX_COUNT
'
```

Expected: `/dev/kvm`, XFS at `/data/cubelet`, `{"status":"ok"}`,
`local-python-envd` READY, `SANDBOX_COUNT 0`.

## ESF Cube config

`$CUBE_WORK/run/factory.toml`:

- `sandbox.provider = "cubesandbox"`
- `cube.api_url = "http://127.0.0.1:3000"`
- `cube.template_id = "tpl-04b27f5683fa4e1380a58122"`
- `cube.proxy_node_ip = "192.168.5.1"`, `proxy_port_http = 443`, `proxy_scheme = "https"`
- `cube.api_key` matches `CUBE_API_KEY` in
  `/usr/local/services/cubetoolbox/.one-click.env` (both mode 600)
- Rotate by changing both values and restarting `cube-sandbox-cube-api`

## Start / stop the worker

```sh
colima ssh -- sudo sh -c '
  cd $ESF_REPO
  nohup $LOCAL_WORK/bin/factory-linux-arm64 worker \
    --config $CUBE_WORK/run/factory.toml \
    > $CUBE_WORK/logs/worker.log 2>&1 &
  echo worker_pid=$!'
```

Stop:

```sh
colima ssh -- sudo pkill -f "factory-linux-arm64 worker"
```

## Run the conformance task

```sh
colima ssh -- sudo sh -c '
  cd $ESF_REPO
  REV=$(git -C testdata/e2e-repo-work rev-parse HEAD)
  $LOCAL_WORK/bin/factory-linux-arm64 run \
    --config $CUBE_WORK/run/factory.toml \
    --local-path $ESF_REPO/testdata/e2e-repo-work \
    --rev "$REV" \
    --task "Change the greeting from \"hello\" to \"hello factory\". Update the tests appropriately so they pass." \
    --agent conformance --verification default \
    --run-id "cube-conformance-$(date +%s)" --wait'
```

Run evidence lands under
`$CUBE_WORK/run/data/runs/<run-id>/`.

## Cube tools

```sh
export CUBE_API_KEY=$(sudo grep '^CUBE_API_KEY=' /usr/local/services/cubetoolbox/.one-click.env | cut -d= -f2)
export CUBE_API_URL=http://127.0.0.1:3000
export CUBE_TEMPLATE_ID=tpl-04b27f5683fa4e1380a58122
export CUBE_PROXY_NODE_IP=192.168.5.1
export CUBE_PROXY_PORT_HTTP=443
export CUBE_PROXY_SCHEME=https
export CUBE_PROBE_HOST_IP=192.168.5.1
export FACTORY_CUBE_VERSION=0.7.3

$CUBE_WORK/bin/cube-smoke
$CUBE_WORK/bin/cube-netprobe -bind 0.0.0.0:18080
```

## Boot and DNS

`cube-sandbox-reconcile.timer` runs 45s after boot, waits for Docker, then
starts the Cube units. This exists because Colima’s restart cycle can stop the
units after the target starts.

`cube-sandbox-dns.service` now runs `/usr/local/bin/cube-dns-route.sh`, which
writes:

```sh
# /etc/dnsmasq.d/cube.conf
server=/cube.app/127.0.0.54#53
```

restarts dnsmasq, and verifies `cube.app`. The unit is active; public DNS
remains on 192.168.5.1.

## Storage

`/data/cubelet` is a 51 G XFS image on the Colima data disk, mounted with
`loop,noatime,prjquota`. Project ID 42 is limited to 45 G. The pre-migration
image is kept at `/mnt/lima-colima/cubelet-xfs.img.pre-quota`.

If the mount disappears after a VM restart, check:

```sh
findmnt /data/cubelet
xfs_quota -x -c 'report -p' /data/cubelet
```

The fstab entry also uses `x-systemd.requires-mounts-for=/mnt/lima-colima` so
the loop image waits for the data disk.

## Stop the stack

```sh
colima ssh -- sudo /tmp/cube-v0.7.3/cube-sandbox-one-click-v0.7.3-arm64/down.sh
colima ssh -- sudo umount /data/cubelet
```

## Known blocker

ESF's qualified Cube template is amd64-only:
`deploy/cube/Dockerfile` contains four `test "$TARGETARCH" = amd64` gates and
ESF's docs state the arm64 agent inventory is not yet accepted. The A6 run uses
a minimal `python:3.12` + envd template instead.
