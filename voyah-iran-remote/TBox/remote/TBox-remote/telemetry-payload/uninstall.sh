#!/bin/sh
set -eu
# Deliberately retain pairings, inbox and blocked senders for reinstall.
rm -f /data/vi-remote/sms-enabled /usr/local/lib/vi-remote/enabled
if [ -f /usr/local/lib/vi-remote/log-retention.sh ]; then
 /bin/sh /usr/local/lib/vi-remote/log-retention.sh restore
fi
stop_status=0
systemctl disable --now vi-remote-agent.service vi-remote-collector.service vi-remote-sms.service || stop_status=$?
/data/vi-remote/bin/r5 r03 --restore
if [ "$stop_status" != 0 ]; then
 echo 'ERROR: SMS overlay restored, but service shutdown needs inspection'
 exit "$stop_status"
fi
/data/vi-remote/bin/r5 r09 restore
/bin/sh /data/vi-remote/bin/factory-network.sh restore
/bin/sh /data/vi-remote/bin/no-network-reboot.sh restore
echo 'DONE: Remote disabled; SMS overlay removed; user data retained'
