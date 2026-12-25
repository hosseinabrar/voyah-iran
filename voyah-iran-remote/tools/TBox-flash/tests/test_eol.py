import hashlib,json,tempfile,unittest
from pathlib import Path
from unittest.mock import patch,Mock
from lib import mpu
from lib.common import Stop
from lib.backup import Backup

VALUE=bytes.fromhex('a137110000000001')
CID='a'*32

class Device:
    def __init__(self,current):
        self.current=current
        self.writes=0
        self.boot='before'
        self.after=VALUE
        self.apply=True
    def push(self,src,dst):
        assert dst==mpu.D+'/eol.private.bin'
        self.payload=src.read_bytes()
    def shell(self,code,**opts):
        if code.endswith('key.py eol-read'):
            return 'VI_RESULT '+json.dumps(dict(status='ready',eol=list(self.current)))
        if code.endswith('key.py eol-restore'):
            self.writes+=1
            if self.apply:self.current=self.payload
            return 'VI_RESULT {"status":"ready"}'
        if 'sha256sum' in code:return hashlib.sha256(self.payload).hexdigest()
        if code.startswith('rm -f '):return ''
        if code.endswith('boot_id'):return self.boot
        if code.endswith('device/cid'):return CID
        if code.endswith('device-nonce'):return 'nonce'
        if code.endswith('mtd_num'):return '37'
        if code.endswith('software_versions.xml'):
            return '<versions><Item name="OEM_Software_Version" value="H97C3630812BP"/><Item name="TBOX_Software_Version" value="2.2.2"/></versions>'
        if code=='sync; reboot':
            self.boot='after'
            self.current=self.after
            return ''
        raise AssertionError(code)
    def wait_new_boot(self,old):return self.boot

class EolTests(unittest.TestCase):
    def setUp(self):
        tmp=tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.log=Mock(path=Path(tmp.name))
        self.store=Backup(self.log.path/'backup','emmc:'+CID)
        self.device=Device(mpu.ERASED_EOL)
    def save(self):
        self.assertEqual(mpu.backup_eol(self.store,VALUE),VALUE)
    def restore(self):
        mpu.restore_eol(self.device,self.store,VALUE,self.log)
    def verify(self):
        with patch.object(mpu,'prepare_python'):
            return mpu.verify_eol_reboot(self.device,'before','emmc:'+CID,'nonce',1,VALUE,self.log)
    def test_round_trip(self):
        self.save()
        self.assertEqual(mpu.backup_eol(self.store,mpu.ERASED_EOL),VALUE)
        self.restore()
        self.assertEqual(self.device.writes,1)
        self.assertEqual(self.verify(),'after')
    def test_no_rewrite(self):
        self.save()
        self.device.current=VALUE
        self.restore()
        self.assertEqual(self.device.writes,0)
    def test_unknown_original(self):
        for v in [bytes(8),mpu.ERASED_EOL,b'bad']:
            with self.assertRaises(Stop):mpu.backup_eol(self.store,v)
        self.assertFalse(self.store.data['files'])
    def test_conflict(self):
        self.save()
        self.device.current=b'X'*8
        with self.assertRaises(Stop):mpu.backup_eol(self.store,self.device.current)
        with self.assertRaises(Stop):self.restore()
        self.assertEqual(self.device.writes,0)
    def test_damage(self):
        self.save()
        next(self.store.folder.glob('*.gz')).write_bytes(b'bad')
        with self.assertRaises(Stop):self.restore()
        self.assertEqual(self.device.writes,0)
    def test_missing_original_never_replaced(self):
        self.save()
        next(self.store.folder.glob('*.gz')).unlink()
        with self.assertRaises(Stop):mpu.backup_eol(self.store,b'X'*8)
    def test_false_ack(self):
        self.save()
        self.device.apply=False
        with self.assertRaises(Stop):self.restore()
        self.assertEqual(self.device.writes,1)
    def test_not_persistent(self):
        self.save()
        self.restore()
        self.device.after=mpu.ERASED_EOL
        with self.assertRaises(Stop):self.verify()
        self.assertEqual(self.device.writes,1)
    def test_no_response(self):
        with patch.object(self.device,'shell',side_effect=Stop('no response')):
            with self.assertRaises(Stop):mpu.read_eol(self.device,timeout=0)
    def test_no_new_boot(self):
        with patch.object(self.device,'wait_new_boot',return_value='before'):
            with self.assertRaises(Stop):self.verify()
