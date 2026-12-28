# ESF local runbook (Colima + podman)

Repo: `$ESF_REPO` (branch `develop` at `85a6f67`)
Evidence: `$LOCAL_WORK/EVIDENCE.md`

## 1. Start Temporal

```sh
cd $ESF_REPO
make temporal-up          # uses deployments/dev/temporal/.env
make temporal-status
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8233/
```

Expected: `factory-temporal` and `factory-temporal-postgresql` healthy; UI 200.

## 2. Start the worker inside Colima

The Linux factory binary and config live outside the VM but on the shared
`$HOME` mount:

```sh
colima ssh -- bash -lc '
  cd $ESF_REPO
  nohup $LOCAL_WORK/bin/factory-linux-arm64 worker \
    --config $LOCAL_WORK/run/factory.toml \
    > $LOCAL_WORK/logs/worker.log 2>&1 &
  echo worker_pid=$!'
```

Wait for:

```text
sandbox provider selected mode=podman provider=podman
factory worker starting ... sandbox.provider=podman
```

## 3. Run the conformance task

```sh
colima ssh -- bash -lc '
  cd $ESF_REPO
  $LOCAL_WORK/bin/factory-linux-arm64 run \
    --config $LOCAL_WORK/run/factory.toml \
    --local-path $ESF_REPO/testdata/e2e-repo-work \
    --rev "$(git -C testdata/e2e-repo-work rev-parse HEAD)" \
    --sandbox-template localhost/esf-template:debian13-node24 \
    --task "Change the greeting from \"hello\" to \"hello factory\". Update the tests appropriately so they pass." \
    --agent conformance --verification default \
    --run-id "local-conformance-$(date +%s)" --wait'
```

Check:

```sh
colima ssh -- bash -lc '$LOCAL_WORK/bin/factory-linux-arm64 \
  sandboxes --config $LOCAL_WORK/run/factory.toml'
```

Expected: `No live sandboxes.` Run evidence is under
`$LOCAL_WORK/run/data/runs/<run-id>/`.

## 4. Stop

```sh
colima ssh -- bash -lc 'pkill -f "factory-linux-arm64 worker" || true'
cd $ESF_REPO && make temporal-down   # data volume preserved
```

## Troubleshooting

- `database run root ... does not match`: podman state was created with a
  different `--runroot`. Use the dedicated roots from `run/factory.toml`
  (`/home/user.guest/.esf-podman/{storage,runroot}`).
- `podman: command not found` inside the VM: install it with
  `colima ssh -- sudo apt-get install -y podman`.
- `template image not found`: rebuild with
  `colima ssh -- bash -lc 'cd $ESF_REPO && ESF_PODMAN_STORAGE_ROOT=$HOME/.esf-podman/storage ESF_PODMAN_RUN_ROOT=$HOME/.esf-podman/runroot ./templates/podman/build.sh'`.
- Worker exits immediately: check
  `$LOCAL_WORK/logs/worker.log` and
  `factory doctor --config ...`.
- `EgressVerified Unknown` for the conformance harness is expected: it is an
  unmanaged harness, so the egress probe is inconclusive by design.
