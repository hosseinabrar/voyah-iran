#!/bin/bash
set -euo pipefail
cd -- "$(dirname -- "$0")"
exec /bin/bash ../voyah-iran-installer/build/ensure-tbox-tools.sh --python build/launch.py "$@"
