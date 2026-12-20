import os, subprocess, tempfile, unittest
from pathlib import Path
PAYLOAD=Path(__file__).resolve().parents[1]/'telemetry-payload'
class PolicyTest(unittest.TestCase):
 def test_apply_repeat_restore_and_unknown_version(self):
  for version in ('2.0.7','2.2.2','2.3.6'):
   with self.subTest(version=version), tempfile.TemporaryDirectory() as tmp:
    r=Path(tmp); base=r/'data/vi-remote'; (base/'bin').mkdir(parents=True)
    target=r/'mnt/hirain_app/usr/etc/modemanager/modemanager.xml';target.parent.mkdir(parents=True);target.write_text('original')
    dns_target=r/'mnt/hirain_app/etc/sysMonitor/sysMonitor.xml';dns_target.parent.mkdir(parents=True);dns_target.write_text('original')
    (base/'bin/no-network-sysmonitor.xml').write_bytes((PAYLOAD/'no-network-sysmonitor.xml').read_bytes())
    (r/'run').mkdir(); tools=r/'tools';tools.mkdir()
    (base/'bin/no-network-reboot.xml').write_bytes((PAYLOAD/'no-network-reboot.xml').read_bytes())
    for name,body in {'mountpoint':'test -f "$2.mock-mounted"','mount':'cp "$2" "$3"; touch "$3.mock-mounted"','umount':'printf original > "$1"; rm "$1.mock-mounted"','pidof':'exit 1'}.items():
     p=tools/name;p.write_text('#!/bin/sh\n'+body+'\n');p.chmod(0o755)
    p=base/'bin/r7';p.write_text('#!/bin/sh\necho '+version+'\n');p.chmod(0o755)
    script=(PAYLOAD/'no-network-reboot.sh').read_text()
    for prefix in ('/data/vi-remote','/mnt/hirain_app','/run/vi-no-network-reboot','/run/vi-no-dns-reboot'):script=script.replace(prefix,str(r)+prefix)
    p=r/'policy.sh';p.write_text(script)
    def run(action):return subprocess.run(['/bin/sh',str(p),action],env={**os.environ,'PATH':str(tools)+':'+os.environ['PATH']},capture_output=True)
    result=run('apply')
    if version=='2.3.6':
     self.assertNotEqual(result.returncode,0);self.assertEqual(target.read_text(),'original');continue
    self.assertEqual(result.returncode,0,result.stderr)
    self.assertEqual(dns_target.read_bytes(),(base/'bin/no-network-sysmonitor.xml').read_bytes())
    old=base/'no-network-reboot/modemanager.xml.old';self.assertEqual(old.read_text(),'original')
    self.assertEqual(run('apply').returncode,0);self.assertEqual(old.read_text(),'original')
    # Upgrade must replace its own older runtime copy, not reject it or
    # overwrite the original backup. Windows payloads can use CRLF.
    source=base/'bin/no-network-reboot.xml'
    source.write_bytes(source.read_bytes().replace(b'\n',b'\r\n'))
    self.assertEqual(run('apply').returncode,0)
    self.assertEqual(target.read_bytes(),source.read_bytes())
    self.assertEqual(old.read_text(),'original')
    target.write_text('foreign overlay')
    self.assertNotEqual(run('apply').returncode,0)
    self.assertNotEqual(run('restore').returncode,0)
    target.write_bytes((r/'run/vi-no-network-reboot.xml').read_bytes())
    self.assertEqual(run('restore').returncode,0);self.assertEqual(target.read_text(),'original');self.assertEqual(dns_target.read_text(),'original')
if __name__=='__main__':unittest.main()
