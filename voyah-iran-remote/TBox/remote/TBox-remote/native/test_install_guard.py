"""Exercise scoped inhibitor/restore without a connected device or OEM processes."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SOURCE = Path(__file__).resolve().parents[1] / 'telemetry-payload/install-guard.sh'

class InstallGuardTest(unittest.TestCase):
    def run_guard(self, accepted=True, mount_ok=True):
        with tempfile.TemporaryDirectory(dir=SOURCE.parent) as tmp:
            base=Path(tmp); guard=base/'guard';guard.mkdir(); target=base/'original.xml';target.write_text('original')
            commands=base/'bin';commands.mkdir(); log=base/'calls'
            scripts={
                'mount': 'echo mount >> "$CALLS"; exit '+('0' if mount_ok else '1'),
                'umount': 'echo umount >> "$CALLS"',
                'pidof': 'if [ -f "$CHANGED" ]; then echo 222; else echo 111; fi',
                'sleep': ':',
                'logread': "echo 'modemanager[222]: get enable_no_net_reboot "+('0' if accepted else '1')+"'",
            }
            for name, body in scripts.items():
                p=commands/name;p.write_text('#!/bin/sh\n'+body+'\n');p.chmod(0o700)
            # Replace only device paths and the signal primitive in this isolated harness.
            script=SOURCE.read_text().replace('G=/run/vi-install-radio-guard',f'G={guard}').replace('target=/mnt/hirain_app/usr/etc/modemanager/modemanager.xml',f'target={target}')
            script=script.replace('set -eu','set -eu\nkill() { echo signal >> "$CALLS"; touch "$CHANGED"; }')
            checker=base/'vi-setup';checker.write_text('#!/bin/sh\nexit '+('0' if accepted else '1')+'\n');checker.chmod(0o700)
            p=base/'guard.sh';p.write_text(script)
            env=dict(os.environ,PATH=str(commands)+':'+os.environ['PATH'],CALLS=str(log),CHANGED=str(base/'changed'))
            result=subprocess.run(['/bin/sh',str(p),'hold'],env=env,capture_output=True,timeout=10)
            self.assertEqual(target.read_text(),'original')
            self.assertFalse((guard/'pid').exists())
            calls=log.read_text().splitlines()
            self.assertEqual('umount' in calls,mount_ok)
            self.assertEqual(result.returncode==0,accepted and mount_ok)
            if mount_ok:self.assertEqual(calls.count('signal'),2)
    def test_confirmed_setting_is_restored_at_lease_end(self):self.run_guard()
    def test_unconfirmed_setting_aborts_and_restores(self):self.run_guard(accepted=False)
    def test_mount_failure_does_not_restart_oem(self):self.run_guard(mount_ok=False)

if __name__=='__main__':unittest.main()
