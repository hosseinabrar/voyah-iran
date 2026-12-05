import subprocess,tempfile,unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
class VersionShell(unittest.TestCase):
 def test_all_legacy_guards_prefer_original(self):
  scripts=[ROOT/'TBox-antenna/payload/connect.sh',ROOT/'TBox-antenna/payload/preflight.sh',ROOT/'TBox-remote/payload/install.sh',ROOT/'TBox-remote/payload/prepare.sh']
  cases=[('',True),('<Item name="TBOX_Software_Version_orig" value="2.0.7"/>',True),('<Item name="TBOX_Software_Version_orig" value="2.2.2"/>',False),('<Item name="TBOX_Software_Version_orig" value=""/>',False)]
  with tempfile.TemporaryDirectory() as td:
   p=Path(td)/'version.xml'
   for source in scripts:
    lines=source.read_text().splitlines();start=next(i for i,s in enumerate(lines) if s.startswith('versions='));end=next(i for i,s in enumerate(lines) if s.startswith('[ "$version" ='))
    body='set -eu\n'+'\n'.join(lines[start:end+1]);body=body.replace('/mnt/hirain_app/usr/etc/software_versions.xml',str(p)).replace('/mnt/hirain_app/etc/software_versions.xml',str(p))
    for extra,ok in cases:
     p.write_text('<versions>\n<Item name="TBOX_Software_Version" value="2.0.7"/>\n'+extra+'\n</versions>')
     result=subprocess.run(['sh','-c',body],capture_output=True)
     self.assertEqual(result.returncode==0,ok,(source,extra,result.stderr))
if __name__=='__main__':unittest.main()
