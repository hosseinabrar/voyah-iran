import importlib.util, io, json, sys, tarfile, tempfile, unittest
from pathlib import Path
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from deploy_static_remote import apply, snapshot, digest

class DeltaTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.web = self.root / 'web'
        self.web.mkdir()
        for name, body in [('unchanged.js', b'same'), ('changed.js', b'old'), ('sw.js', b'old-worker')]:
            (self.web/name).write_bytes(body)
        self.new = {'unchanged.js': b'same', 'changed.js': b'new', 'new.js': b'added', 'sw.js': b'new-worker'}
        import hashlib
        self.manifest = {n: hashlib.sha256(b).hexdigest() for n,b in self.new.items()}
        self.expected = snapshot(self.web, self.manifest)
        self.archive = self.root / 'delta.tgz'
        with tarfile.open(self.archive, 'w:gz') as t:
            for name, body in self.new.items():
                if self.expected[name] == self.manifest[name]: continue
                info = tarfile.TarInfo(name); info.size = len(body)
                t.addfile(info, io.BytesIO(body))
    def run_apply(self, verify=lambda names: None):
        return apply(self.web, self.manifest, self.expected, self.archive,
                     self.root/'backup', verify, lambda: ['active','same-config'])
    def test_single_backup_slot_replaces_older_release(self):
        backup=self.root/'backup'
        backup.mkdir()
        (backup/'obsolete').write_text('older backup')
        self.run_apply()
        self.assertFalse((backup/'obsolete').exists())
        self.assertEqual(json.loads((backup/'restore.json').read_text())['added'],['new.js'])
        self.assertEqual((backup/'files/changed.js').read_bytes(),b'old')
        self.assertFalse(list(self.root.glob('.web-deploy-stage-*')))
    def test_delta_and_worker_last(self):
        untouched = (self.web/'unchanged.js').stat().st_mtime_ns
        changed = self.run_apply()
        self.assertEqual(changed, ['changed.js','new.js','sw.js'])
        self.assertEqual(snapshot(self.web,self.manifest),self.manifest)
        self.assertEqual((self.web/'unchanged.js').stat().st_mtime_ns,untouched)
        self.assertEqual((self.root/'backup/files/changed.js').read_bytes(),b'old')
    def test_failed_https_rolls_back_added_and_changed(self):
        def fail(names): raise RuntimeError('HTTPS failed')
        with self.assertRaisesRegex(RuntimeError,'HTTPS'): self.run_apply(fail)
        self.assertEqual(snapshot(self.web,self.manifest),self.expected)
    def test_server_edit_during_upload_rejected(self):
        (self.web/'changed.js').write_bytes(b'manual edit')
        with self.assertRaisesRegex(RuntimeError,'during upload'): self.run_apply()
        self.assertEqual((self.web/'changed.js').read_bytes(),b'manual edit')
        self.assertFalse((self.web/'new.js').exists())
    def test_corrupt_bundle_rejected_before_mutation(self):
        self.manifest['changed.js']='bad'
        with self.assertRaisesRegex(ValueError,'checksum'): self.run_apply()
        self.assertEqual(snapshot(self.web,self.manifest),self.expected)
    def test_unmanaged_assets_preserved(self):
        (self.web/'old-client-asset.js').write_bytes(b'keep')
        self.run_apply()
        self.assertEqual((self.web/'old-client-asset.js').read_bytes(),b'keep')
if __name__=='__main__': unittest.main()
