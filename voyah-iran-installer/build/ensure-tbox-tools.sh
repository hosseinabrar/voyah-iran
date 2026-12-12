#!/bin/bash
# Bootstrap build tools, then run the requested command with the updated PATH.
set -euo pipefail
export PATH="/opt/homebrew/bin:/usr/local/bin:/opt/homebrew/opt/llvm/bin:/usr/local/opt/llvm/bin:$PATH"
ensure_brew() {
    if ! command -v brew >/dev/null 2>&1; then
        echo 'Installing Homebrew build prerequisites; macOS may request your password.' >&2
        local installer
        installer="$(curl --fail --show-error --silent --location https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"
        /bin/bash -c "$installer"
    fi
    command -v brew >/dev/null 2>&1 || { echo 'Homebrew installation did not complete: https://brew.sh' >&2; exit 1; }
}
python_ok() { "${VI_PYTHON:-python3}" -c 'import sys; assert sys.version_info >= (3,10)' >/dev/null 2>&1; }
go_ok() { command -v go >/dev/null 2>&1 && go version | awk '{sub(/^go/,"",$3); split($3,v,"."); exit !(v[1]>1 || (v[1]==1 && v[2]>=25))}'; }
clang_ok() { command -v clang >/dev/null 2>&1 && clang --print-targets 2>/dev/null | grep -q aarch64; }
if ! python_ok; then
    ensure_brew
    brew install python@3.12
    export VI_PYTHON="$(brew --prefix python@3.12)/bin/python3.12"
fi
if ! git --version >/dev/null 2>&1; then
    ensure_brew
    brew install git
fi
if ! go_ok; then
    ensure_brew
    if brew list --versions go >/dev/null 2>&1; then brew upgrade go; else brew install go; fi
fi
if ! clang_ok; then
    ensure_brew
    brew install llvm
    export PATH="$(brew --prefix llvm)/bin:$PATH"
fi
python_ok && go_ok && clang_ok && git --version >/dev/null || { echo 'Build tools are not ready; resolve the installation error above and retry Publish.' >&2; exit 1; }
# Select the bootstrapped Python explicitly instead of an older system executable.
if [ "${1:-}" = '--python' ]; then shift; exec "${VI_PYTHON:-python3}" "$@"; fi
exec "$@"
