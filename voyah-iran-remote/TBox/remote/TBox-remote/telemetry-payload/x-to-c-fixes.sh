#!/bin/sh
set -eu

export LC_ALL=C

# ============================================================
# Configuration
# ============================================================

SERVICE="gdbus.hcommon.systemparam"
OBJECT="/gdbus/hcommon/systemparam"
INTERFACE="gdbus.hcommon.systemparam"
PROCESS="systemparam"

BACKUP_DIR="/mnt/hirain_data/app/diagservice/backup"
DID_FILE="/usr/etc/diagservice/tbox_did.xml"

MAX_RETRIES=30
RETRY_DELAY=1

# ============================================================
# Validate VIN
# ============================================================

vin="${1:-}"

# Reject invalid VIN characters
case "$vin" in
    *[!A-HJ-NPR-Z0-9]*) exit 1 ;;
esac

# VIN must be exactly 17 characters
[ "${#vin}" -eq 17 ] || exit 1

# ============================================================
# Encode VIN as Base64
# ============================================================

vin_b64=$(printf '%s' "$vin" | base64)

# A 17-byte VIN must produce 24 Base64 characters
[ "${#vin_b64}" -eq 24 ] || exit 1

# ============================================================
# Find dynamic D-Bus address
# ============================================================

DBUS_ADDR=""
retry=0

# Wait for D-Bus service after reboot
while [ "$retry" -lt "$MAX_RETRIES" ]; do

    # Get systemparam process ID
    pid=$(pidof "$PROCESS" 2>/dev/null || true)

    case "$pid" in
        ''|*[!0-9]*) ;;
        *)
            # Extract D-Bus address from process environment
            DBUS_ADDR=$(
                tr '\000' '\n' < "/proc/$pid/environ" |
                sed -n 's/^DBUS_SESSION_BUS_ADDRESS=//p'
            )

            # Verify D-Bus service availability
            if [ -n "$DBUS_ADDR" ] &&
               busctl --address="$DBUS_ADDR" \
                   --timeout=2s \
                   call org.freedesktop.DBus \
                   /org/freedesktop/DBus \
                   org.freedesktop.DBus \
                   NameHasOwner s "$SERVICE" 2>/dev/null |
                   grep -qx 'b true'; then
                break
            fi
            ;;
    esac

    retry=$((retry + 1))
    sleep "$RETRY_DELAY"

done

# Abort if D-Bus service is unavailable
[ "$retry" -lt "$MAX_RETRIES" ] || exit 1

# ============================================================
# Set VIN via D-Bus
# ============================================================

busctl --address="$DBUS_ADDR" \
    call "$SERVICE" \
    "$OBJECT" \
    "$INTERFACE" \
    setSystemparam ss vin "$vin" >/dev/null

# ============================================================
# Update runtime XML files
# ============================================================

for xml in "$BACKUP_DIR/runtime.01.xml" \
           "$BACKUP_DIR/runtime.02.xml"; do

    # Skip missing XML files
    [ -f "$xml" ] || continue

    # Skip files without a VIN key
    grep -Fq '<key name="vin">' "$xml" || continue

    # Replace Base64-encoded VIN
    sed -i "s|<key name=\"vin\">[^<]*</key>|<key name=\"vin\">$vin_b64</key>|" "$xml"

    # Verify VIN replacement
    grep -Fq "<key name=\"vin\">$vin_b64</key>" "$xml" || exit 1

    # --------------------------------------------------------
    # Generate CRC32 over raw XML bytes
    # --------------------------------------------------------

    # Extract binary Little Endian CRC32 from gzip trailer
    gzip -c "$xml" | tail -c 8 | head -c 4 > "${xml}.crc"

    # Verify CRC file size
    [ "$(wc -c < "${xml}.crc")" -eq 4 ] || exit 1

done

# ============================================================
# Update VIN attributes in tbox_did.xml
# ============================================================

if [ -f "$DID_FILE" ]; then

    # Remove existing VIN init and master attributes
    # Set init and master to true
    sed -i '/<Item name="VIN" /{
        s/ init="[^"]*"//g
        s/ master="[^"]*"//g
        s| config="true"| init="true" master="true" config="true"|
    }' "$DID_FILE"

    # Verify VIN attributes
    grep -q '<Item name="VIN" .*init="true" master="true"' \
        "$DID_FILE" || exit 1

fi

# ============================================================
# Flush filesystem changes
# ============================================================

sync

# ============================================================
# Completed
# ============================================================

exit 0