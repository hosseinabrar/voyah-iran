#!/bin/bash
cd "$(dirname "$0")" || exit 1
python3 build-release.py
status=$?
read -r -p 'Press Enter to close...'
exit "$status"
