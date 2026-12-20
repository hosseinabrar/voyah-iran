#!/bin/bash
cd "$(dirname "$0")" || exit 1
if ! command -v python3 >/dev/null; then
 echo 'Python 3 is required: https://www.python.org/downloads/macos/'
 read -r -p 'Press Enter to close...';exit 1
fi
caffeinate -dimsu python3 flash.py mcu
status=$?
read -r -p 'Press Enter to close...'
exit "$status"
