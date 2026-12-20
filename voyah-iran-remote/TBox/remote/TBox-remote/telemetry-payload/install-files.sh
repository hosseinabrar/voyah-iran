#!/bin/sh
# Shared by USB and headunit staging. Never patch executable bytes here.
# Only caller-listed application files, under the installation lock.
# Never walk the data tree: OEM restore files and paired devices live there.
vi_clean_artifacts() (
 set -eu
 for file in "$@"; do
  for artifact in "$file.old" "$file.old.new" "$file.new"; do
   [ ! -L "$artifact" ] || exit 1
   if [ -f "$artifact" ]; then rm "$artifact"; fi
  done
 done
)

vi_replace() (
 set -eu
 src=$1 dst=$2 mode=$3
 [ -f "$src" ] && [ ! -L "$src" ] || exit 1
 [ ! -L "$dst" ] || exit 1
 vi_clean_artifacts "$dst"
 mkdir -p "$(dirname "$dst")"
 if [ -e "$dst" ]; then
  [ -f "$dst" ] || exit 1
  if cmp -s "$src" "$dst"; then
   chmod "$mode" "$dst"
   exit 0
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

# Estimate peak additional KiB on the actual install volume before replacing
# any file. Running binaries can keep the previous inode in use until restart.
vi_file_kib() {
 bytes=$(wc -c < "$1") || return 1
 echo $(((bytes + 4095) / 4096 * 4))
}

vi_check_space() (
 set -eu
 volume=$1
 shift
 available=$(df -Pk "$volume" | awk 'END {print $4}')
 case "$available" in ''|*[!0-9]*) echo 'ERROR: I113'; exit 1;; esac
 used=0
 peak=0
 for name in "$@"; do
  case "$name" in
   manifest.*) target="$volume/package-$name";;
   *) target="$volume/bin/$name";;
  esac
  if [ -f "$target" ] && cmp -s "$name" "$target"; then continue; fi
  size=$(vi_file_kib "$name") || { echo 'ERROR: I113'; exit 1; }
  old=0
  if [ -f "$target" ]; then
   old=$(vi_file_kib "$target") || { echo 'ERROR: I113'; exit 1; }
  fi
  used=$((used + size))
  if [ "$used" -gt "$peak" ]; then peak=$used; fi
  case "$name" in
   r1|r2|r7) ;; # Old executable may still be mapped until service restart.
   *) used=$((used - old));;
  esac
 done
 required=$((peak + 1024))
 printf 'VI_DIAG storage_available_kib=%s storage_required_kib=%s\n' "$available" "$required"
 [ "$available" -ge "$required" ] || { echo 'ERROR: I112'; exit 1; }
)

vi_validate_bin() (
 set -eu
 directory=$1
 shift
 for entry in "$directory"/* "$directory"/.[!.]* "$directory"/..?*; do
  [ ! -L "$entry" ] || exit 1
  [ -e "$entry" ] || continue
  [ -f "$entry" ] || exit 1
  case " $* " in
   *" ${entry##*/} "*) ;;
   *) exit 1 ;;
  esac
 done
)

vi_activate_code() (
 set -eu
 mounted=no
 if mountpoint -q "$BASE/bin"; then mounted=yes; fi
 /bin/sh ./bootstrap.sh --activate "$CODE/bin"
 if ! result=$("$BASE/bin/r7" r10 "$versions") || [ "$result" != "$version" ]; then
  if [ "$mounted" = no ]; then umount "$BASE/bin"; fi
  exit 1
 fi
 vi_replace bootstrap.sh "$HOME_BASE/bootstrap.sh" 700
 vi_write_path "$CODE/bin" "$HOME_BASE/bin-storage"
)

vi_write_path() (
 set -eu
 vi_clean_artifacts "$2"
 printf '%s\n' "$1" > "$2.new"
 chmod 600 "$2.new"
 sync
 mv "$2.new" "$2"
 sync
)

# A non-recursive parent bind exposes the covered legacy directory only.
# Keep the mount private to the installation and never traverse state files.
vi_retire_bin() (
 set -eu
 mountpoint -q "$BASE/bin"
 alias_dir=$(mktemp -d /run/vi-remote-legacy.XXXXXX)
 trap 'rmdir "$alias_dir"' EXIT
 mount --bind "$BASE" "$alias_dir"
 trap 'umount "$alias_dir" && rmdir "$alias_dir"' EXIT
 old="$alias_dir/bin"
 [ -d "$old" ] && [ ! -L "$old" ] || exit 1
 active=$(stat -c '%d:%i' "$BASE/bin")
 original=$(stat -c '%d:%i' "$old")
 [ "$active" != "$original" ] || exit 1
 for name in "$@"; do
  if [ -f "$old/$name" ] && [ ! -L "$old/$name" ]; then rm "$old/$name"; fi
 done
)
