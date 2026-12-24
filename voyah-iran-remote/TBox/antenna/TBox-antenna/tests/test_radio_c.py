import hashlib
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class RadioTests(unittest.TestCase):
    def test_detect(self):
        with tempfile.TemporaryDirectory() as temp:
            xml = Path(temp)/'versions'
            script = (ROOT/'detect.sh').read_text().replace('/mnt/hirain_app/usr/etc/software_versions.xml', str(xml))
            for version, original, expected in [('2.0.7','','X207'), ('2.2.2','','C222'),
                                                ('2.0.7','2.2.2','C222'), ('2.0.7','2.3.6','')]:
                model = 'H97X' if version == '2.0.7' else 'H97C'
                data = f'<Item name="OEM_Software_Version" value="{model}"/><Item name="TBOX_Software_Version" value="{version}"/>'
                if original:
                    data += f'<Item name="OEM_Software_Version_orig" value="H97C"/><Item name="TBOX_Software_Version_orig" value="{original}"/>'
                xml.write_text(data)
                r = subprocess.run(['sh','-c',script],capture_output=True,text=True)
                self.assertEqual(r.stdout.strip(),expected)
                self.assertEqual(r.returncode==0,bool(expected))

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.images = {'md1img': b'new modem','md1dsp': b'new dsp'}
        for name, data in self.images.items():
            (self.root/name).write_bytes(b'O'*32)
            (self.root/(name+'.img')).write_bytes(data)
        (self.root/'SHA256SUMS').write_text(''.join(
            hashlib.sha256(data).hexdigest()+'  '+name+'.img\n' for name,data in self.images.items()))

    def apply(self,action='install',ok=True):
        script = (ROOT/'radio-c/apply.sh').read_text()
        script = script.replace('/tmp/TBox-antenna-c','.').replace('/tmp/TBox-antenna-radio.lock','lock')
        script = script.replace('sh /tmp/TBox-antenna-detect.sh','echo C222').replace('/mnt/ota','./store')
        script = script.replace('cat /sys/class/ubi/ubi0/mtd_num','echo 33').replace('/proc/mtd','mtd')
        script = script.replace('cap=41943040','cap=32').replace('cap=10485760','cap=32')
        (self.root/'mtd').write_text('mtd33: 05a00000 00040000 "system"\nmtd17: 02800000 00040000 "md1img"\nmtd18: 00a00000 00040000 "md1dsp"\n')
        (self.root/'mounts').write_text('disk ./store ext4')
        script = script.replace('/proc/mounts','mounts')
        mocks = """
id(){ echo 0; }
pidof(){ return 1; }
flock(){ :; }
sync(){ :; }
df(){ echo 'disk 0 0 123456'; }
stat(){ wc -c < "$3" | tr -d ' '; }
sha256sum(){ shasum -a 256 "$@"; }
fotainfo(){ printf 'activeslot:0\\nFOTA TYPE:NULL (0)\\nswcount:0\\n'; }
mtdimg(){
 if [ "$1" = -n ]; then head -c "$2" "$4" > "$5"; return; fi
 echo "$2" >> writes
 (cat "$3"; printf '%032d' 0) | head -c 32 > "$2"
 if [ "$3" = md1dsp.img ] && [ -f inject ]; then return 1; fi
}
"""
        r=subprocess.run(['sh','-c',mocks+script,'sh',action],cwd=self.root,capture_output=True,text=True)
        self.assertEqual(r.returncode==0,ok,r.stdout+r.stderr)

    def test_roundtrip(self):
        self.apply()
        self.apply()
        self.assertEqual((self.root/'writes').read_text().splitlines(), list(self.images))
        self.apply('uninstall')
        for name in self.images:
            self.assertEqual((self.root/name).read_bytes(),b'O'*32)

    def test_rollback(self):
        (self.root/'inject').touch()
        self.apply(ok=False)
        self.assertTrue((self.root/'writes').exists())
        for name in self.images:
            self.assertEqual((self.root/name).read_bytes(),b'O'*32)

    def test_bad_image(self):
        (self.root/'md1dsp.img').write_bytes(b'bad')
        self.apply(ok=False)
        self.assertFalse((self.root/'writes').exists())
