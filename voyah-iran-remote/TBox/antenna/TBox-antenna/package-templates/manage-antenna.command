#!/bin/bash
set -eu
cd "$(dirname "$0")"
read -r -p '1. Install  2. Uninstall: ' action
case "$action" in
    1) exec /bin/bash ./host_mac.sh install ;;
    2) exec /bin/bash ./host_mac.sh uninstall ;;
    *) exit 1 ;;
esac
