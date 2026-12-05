import os, subprocess, tempfile, unittest
from pathlib import Path
P=Path(__file__).resolve().parents[1]/'telemetry-payload'
class Policy(unittest.TestCase):
 def test_apply_repeat_restore_and_foreign_mount(self):
  with tempfile.TemporaryDirectory() as td:
   r=Path(td);base=r/'data';(base/'bin').mkdir(parents=True);tools=r/'tools';tools.mkdir();hosts=r/'hosts';original='127.0.0.1 localhost\n10.1.1.1 keep.local dcvppki.dfmc.com.cn\n';hosts.write_text(original)
   (base/'bin/factory-domains.txt').write_bytes((P/'factory-domains.txt').read_bytes())
   script=(P/'factory-network.sh').read_text().replace('BASE=/data/vi-remote','BASE='+str(base)).replace('HOSTS=/etc/hosts','HOSTS='+str(hosts))
   target=r/'policy.sh';target.write_text(script)
   mocks={'flock':'exit 0','ip':'echo "$*" >> "$MOCK_ROOT/routes"','mountpoint':'test -f "$MOCK_ROOT/mounted"','mount':'cp "$3" "$MOCK_ROOT/original"; cp "$2" "$3"; touch "$MOCK_ROOT/mounted"','umount':'cp "$MOCK_ROOT/original" "$1"; rm "$MOCK_ROOT/mounted"'}
   for name,body in mocks.items():
    p=tools/name;p.write_text('#!/bin/sh\n'+body+'\n');p.chmod(0o755)
   env=dict(os.environ,PATH=str(tools)+':'+os.environ['PATH'],MOCK_ROOT=str(r))
   def run(action='apply'):return subprocess.run(['sh',str(target),action],env=env,capture_output=True,text=True)
   self.assertEqual(run().returncode,0);first=hosts.read_text();self.assertIn('10.1.1.1 keep.local',first);self.assertIn('192.0.2.1 dcvppki.dfmc.com.cn',first);self.assertIn('100::1 dcvppki.dfmc.com.cn',first)
   self.assertEqual(run().returncode,0);self.assertEqual(hosts.read_text(),first);self.assertEqual((base/'factory-network/hosts.old').read_text(),original)
   self.assertEqual(run('restore').returncode,0);self.assertEqual(hosts.read_text(),original)
   (r/'mounted').touch();self.assertNotEqual(run().returncode,0);self.assertEqual(hosts.read_text(),original)
 def test_scope_and_packaging(self):
  domains=(P/'factory-domains.txt').read_text().splitlines();self.assertEqual(len(domains),len(set(domains)))
  self.assertTrue(all(d.endswith('.dfmc.com.cn') for d in domains));self.assertNotIn('dfmc.com.cn',domains)
  for n in ['factory-network.sh','factory-domains.txt']:
   self.assertIn(n,(P/'install.sh').read_text());self.assertIn(n,(P.parent/'build-release.py').read_text())
if __name__=='__main__':unittest.main()
