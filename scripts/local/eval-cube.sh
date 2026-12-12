#!/usr/bin/env bash
# Eval-first gates for the local macOS + Colima CubeSandbox test drive.
#
# Run INSIDE the Colima VM. It checks Cube health and auth, the READY template,
# sandbox leaks, an optional cube-smoke round-trip, and an optional
# `factory doctor`. It never installs or edits anything.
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

CUBE_API_URL="${CUBE_API_URL:-http://127.0.0.1:3000}"
CUBE_TEMPLATE_ID="${CUBE_TEMPLATE_ID:-}"
CUBE_API_KEY_FILE="${CUBE_API_KEY_FILE:-}"

if [ -z "${CUBE_API_KEY:-}" ] && [ -n "${CUBE_API_KEY_FILE}" ] && [ -r "${CUBE_API_KEY_FILE}" ]; then
  CUBE_API_KEY="$(grep '^CUBE_API_KEY=' "${CUBE_API_KEY_FILE}" | cut -d= -f2-)"
fi

if [ -z "${CUBE_API_KEY}" ]; then
  fail "CUBE_API_KEY is empty (set it or CUBE_API_KEY_FILE)"
else
  export CUBE_API_KEY
fi

health="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 5 "${CUBE_API_URL}/health" || true)"
if [ "${health}" = "200" ]; then
  pass "health 200"
else
  fail "health returned ${health}"
fi

if [ -n "${CUBE_API_KEY}" ]; then
  bare="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 5 "${CUBE_API_URL}/v2/sandboxes" || true)"
  keyed="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 5 -H "X-API-Key: ${CUBE_API_KEY}" "${CUBE_API_URL}/v2/sandboxes" || true)"
  if [ "${bare}" = "401" ]; then
    pass "auth rejects bare request (401)"
  else
    fail "bare auth returned ${bare}"
  fi
  if [ "${keyed}" = "200" ]; then
    pass "auth accepts key (200)"
  else
    fail "keyed auth returned ${keyed}"
  fi
fi

if [ -n "${CUBE_TEMPLATE_ID}" ]; then
  if cubemastercli tpl list 2>/dev/null | awk -v id="${CUBE_TEMPLATE_ID}" '$1 == id && $3 == "READY" { found = 1 } END { exit !found }'; then
    pass "template ${CUBE_TEMPLATE_ID} is READY"
  else
    fail "template ${CUBE_TEMPLATE_ID} is not READY"
  fi
else
  warn "CUBE_TEMPLATE_ID is empty; template and smoke gates skipped"
fi

if cubemastercli ls 2>/dev/null | awk '$1 == "SANDBOX_COUNT" && $2 == 0 { found = 1 } END { exit !found }'; then
  pass "no leaked sandboxes"
else
  fail "sandbox count is not zero"
fi

if [ -n "${CUBE_TEMPLATE_ID}" ] && [ -n "${CUBE_SMOKE_BIN:-}" ] && [ -x "${CUBE_SMOKE_BIN}" ]; then
  if "${CUBE_SMOKE_BIN}" >/tmp/eval-cube-smoke.log 2>&1; then
    pass "cube-smoke round-trip"
  else
    fail "cube-smoke failed; see /tmp/eval-cube-smoke.log"
  fi
  if cubemastercli ls 2>/dev/null | awk '$1 == "SANDBOX_COUNT" && $2 == 0 { found = 1 } END { exit !found }'; then
    pass "no leaked sandboxes after smoke"
  else
    fail "sandbox count is not zero after smoke"
  fi
elif [ -n "${CUBE_TEMPLATE_ID}" ]; then
  warn "CUBE_SMOKE_BIN is unset or not executable; smoke skipped"
fi

if [ -n "${FACTORY_BIN:-}" ] && [ -n "${FACTORY_CONFIG:-}" ] && [ -x "${FACTORY_BIN}" ]; then
  if "${FACTORY_BIN}" doctor --config "${FACTORY_CONFIG}" --output json >/tmp/eval-factory-doctor.json 2>/tmp/eval-factory-doctor.err &&
    python3 - /tmp/eval-factory-doctor.json <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as handle:
    report = json.load(handle)
sys.exit(0 if report.get("passed") else 1)
PY
  then
    pass "factory doctor"
  else
    fail "factory doctor failed; see /tmp/eval-factory-doctor.json and .err"
  fi
elif [ -n "${FACTORY_BIN:-}" ] || [ -n "${FACTORY_CONFIG:-}" ]; then
  warn "FACTORY_BIN and FACTORY_CONFIG must both be set and executable; doctor skipped"
else
  warn "FACTORY_BIN/FACTORY_CONFIG unset; doctor skipped"
fi

printf '\n%d FAIL, %d WARN\n' "${fails}" "${warns}"
[ "${fails}" -eq 0 ]
