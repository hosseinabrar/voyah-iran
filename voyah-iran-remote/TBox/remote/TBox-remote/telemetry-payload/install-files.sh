#!/bin/sh
# Shared by USB and headunit staging. Never patch executable bytes here.
# Callers hold the installation lock. Keep ONE original, including on retries.
vi_replace() (
 set -eu
 src=$1 dst=$2 mode=$3
 [ -f "$src" ] && [ ! -L "$src" ] || exit 1
 [ ! -L "$dst" ] && [ ! -L "$dst.old" ] || exit 1
 mkdir -p "$(dirname "$dst")"
 if [ -e "$dst" ]; then
  [ -f "$dst" ] || exit 1
  if [ ! -e "$dst.old" ]; then
   cp -p "$dst" "$dst.old.new"
   cmp -s "$dst" "$dst.old.new" || exit 1
   sync
   mv "$dst.old.new" "$dst.old"
  fi
 fi
 cp "$src" "$dst.new"
 chmod "$mode" "$dst.new"
 cmp -s "$src" "$dst.new" || exit 1
 sync
 mv "$dst.new" "$dst"
)

vi_checkpoint() {
 # Compact support code; no credentials, phone numbers or raw OEM responses.
 printf 'VI_INSTALL %s %s\n' "$1" "$2"
}
