"""Exercise the actual retention script with isolated fake mounts and systemd."""
from pathlib import Path
import tempfile, subprocess, unittest

PAYLOAD=Path(__file__).resolve().parents[1]/'telemetry-payload'

class Retention(unittest.TestCase):
    def test_order(self):
        install=(PAYLOAD/'install.sh').read_text()
        self.assertLess(install.index('case "$version"'),install.index('log-retention.sh install'))
        self.assertLess(install.index('log-retention.sh install'),install.index('df -Pk'))
        self.assertIn('log-retention.sh" boot',(PAYLOAD/'bootstrap.sh').read_text())
        self.assertIn('log-retention.sh restore',(PAYLOAD/'uninstall.sh').read_text())

    def test_profiles(self):
        for version,count,flags in [('H97X3630812AF',30,'-C128 -f /etc/syslog/syslog.conf -S -D'),
                                    ('H97C3630812BP',23,'-C10000 -f /etc/syslog/syslog.conf')]:
            with self.subTest(version=version), tempfile.TemporaryDirectory() as d:
                r=Path(d).resolve()
                mount=r/'mnt/hirain_extdata'
                logs=mount/'logs' if version=='H97X3630812AF' else mount
                logs.mkdir(parents=True)
                for name in ['etc/default','run','proc/99']:
                    (r/name).mkdir(parents=True,exist_ok=True)
                defaults=r/'etc/default/busybox-syslog'
                original=f'OPTIONS="-s30720 -b{count} {flags}"\n'
                defaults.write_text(original)
                script=(PAYLOAD/'log-retention.sh').read_text()
                for prefix in ['/mnt/hirain_extdata','/run/','/etc/default/','/proc/']:
                    script=script.replace(prefix,d+prefix)
                wrapper='''
mountpoint() { test -d "$2"; }
sleep() { :; }
systemctl() {
 case "$1" in
  show) echo 99;;
  daemon-reload) :;;
  restart)
   if [ -f "$drop" ] && [ ! -f broken ]; then
    . "$envfile"
    printf '%s\\000' syslogd -n $OPTIONS > proc/99/cmdline
   else
    echo factory > proc/99/cmdline
   fi;;
  *) exit 99;;
 esac
}
'''
                (r/'policy').write_text(wrapper+script)
                def run(mode,ok=True):
                    result=subprocess.run(['/bin/sh','policy',mode,version],cwd=r,capture_output=True)
                    self.assertEqual(result.returncode==0,ok,result.stderr)
                for n in range(count):
                    (logs/f'messages.{n}').write_text('archive')
                protected=['messages','messages.extra','messages.1.gz','paired','core_file','messages.99']
                for name in protected:
                    (logs/name).write_text('keep')
                (logs/'messages.1').unlink()
                (logs/'messages.1').symlink_to(logs/'paired')
                run('install')
                self.assertEqual({f.name for f in logs.iterdir()},set(protected+['messages.1']))
                self.assertTrue((logs/'messages.1').is_symlink())
                for name in protected:
                    self.assertEqual((logs/name).read_text(),'keep')
                env=r/'run/vi-remote-syslog.env'
                self.assertEqual(env.read_text(),f'OPTIONS="-s10240 -b2 {flags}"\n')
                run('restore')
                self.assertFalse(env.exists())
                (logs/'messages.0').write_text('recent')
                run('boot')
                self.assertTrue(env.exists())
                self.assertEqual((logs/'messages.0').read_text(),'recent')
                run('restore')
                (r/'broken').touch()
                run('boot',False)
                self.assertFalse(env.exists())
                self.assertEqual(defaults.read_text(),original)
                defaults.write_text('OPTIONS="unknown"')
                run('install',False)
                self.assertTrue((logs/'messages.0').exists())
