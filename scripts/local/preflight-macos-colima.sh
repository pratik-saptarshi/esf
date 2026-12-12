#!/usr/bin/env bash
# Read-only preflight for the macOS + Colima CubeSandbox test drive.
#
# Checks the host, the Colima VM, KVM, XFS/prjquota, and the Cube ports. It
# never starts, stops, installs, or edits anything.
set -euo pipefail

fails=0
warns=0

pass() { printf 'PASS  %s\n' "$*"; }
warn() {
  printf 'WARN  %s\n' "$*"
  warns=$((warns + 1))
}
fail() {
  printf 'FAIL  %s\n' "$*"
  fails=$((fails + 1))
}

need() {
  if command -v "$1" >/dev/null 2>&1; then
    pass "command: $1"
  else
    fail "missing command: $1"
  fi
}

vm() { colima ssh -- sh -c "$1"; }

usage() {
  cat <<'EOF'
usage: preflight-macos-colima.sh [--help]

Read-only. Exit 0 when no FAIL checks remain; WARN is informational.
EOF
}

case "${1:-}" in
--help | -h)
  usage
  exit 0
  ;;
esac

if [ "$(uname -s)" = "Darwin" ]; then
  pass "host is Darwin"
else
  fail "host is not Darwin"
fi
if [ "$(uname -m)" = "arm64" ]; then
  pass "host is arm64"
else
  fail "host is not arm64"
fi

need colima
need docker
need curl
need rsync

if ! command -v colima >/dev/null 2>&1; then
  printf '\n%d FAIL, %d WARN\n' "$fails" "$warns"
  exit 1
fi

if colima status >/dev/null 2>&1; then
  pass "Colima is running"
else
  fail "Colima is not running"
  printf '\n%d FAIL, %d WARN\n' "$fails" "$warns"
  exit 1
fi

if vm 'test -e /dev/kvm'; then
  pass "VM exposes /dev/kvm"
else
  fail "VM has no /dev/kvm (check vmType=vz and nestedVirtualization=true)"
fi

# shellcheck disable=SC2016  # $ID expands in the VM, not on the host.
os_id="$(vm '. /etc/os-release 2>/dev/null && printf "%s" "$ID"' 2>/dev/null || true)"
case "$os_id" in
ubuntu) pass "VM is Ubuntu ($os_id)" ;;
*) warn "unexpected VM OS: ${os_id:-unknown}" ;;
esac

mount_opts="$(vm 'findmnt -no FSTYPE,OPTIONS /data/cubelet' 2>/dev/null || true)"
case "$mount_opts" in
*xfs*prjquota*) pass "/data/cubelet is xfs with prjquota" ;;
*xfs*) warn "/data/cubelet is xfs without prjquota: ${mount_opts}" ;;
*) fail "/data/cubelet is not mounted xfs: ${mount_opts:-missing}" ;;
esac

if vm 'command -v xfs_quota >/dev/null 2>&1'; then
  pass "xfs_quota is installed in the VM"
else
  fail "xfs_quota is missing in the VM"
fi

for port in 3000 3010 8089; do
  if vm "ss -ltn | grep -q ':${port} '"; then
    pass "VM port ${port} is listening"
  else
    warn "VM port ${port} is not listening"
  fi
done

printf '\n'
vm 'df -h /mnt/lima-colima | tail -1' 2>/dev/null || true
printf '\n%d FAIL, %d WARN\n' "$fails" "$warns"
[ "$fails" -eq 0 ]
