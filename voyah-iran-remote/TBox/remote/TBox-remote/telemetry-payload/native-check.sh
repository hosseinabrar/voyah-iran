#!/bin/sh
set -eu
BASE=/data/vi-remote
rm -f "$BASE/native-ready"
"$BASE/bin/r4" --probe > "$BASE/native-probe.log" 2>&1
# Check the exact structured result, not just the helper exit code.
grep -Eq '^VI_RESULT [[:space:]]*\{.*"status"[[:space:]]*:[[:space:]]*"ready"[[:space:]]*[,}]' "$BASE/native-probe.log"
touch "$BASE/native-ready"
chmod 600 "$BASE/native-ready"
