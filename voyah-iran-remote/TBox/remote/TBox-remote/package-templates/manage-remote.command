#!/bin/bash
set -eu
cd "$(dirname "$0")"
arch=$(uname -m)
if [ "$arch" = x86_64 ]; then arch=amd64; fi
read -r -p '1. Install  2. Uninstall: ' action
case "$action" in
    1) ;;
    2) set -- -uninstall ;;
    *) exit 1 ;;
esac
exec "./dist/telemetry-install-darwin-$arch" -root "$PWD" "$@"
