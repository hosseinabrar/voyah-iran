"""Exercise the shared install preflight in an isolated fake device filesystem."""
import pathlib,subprocess,tempfile,unittest
ROOT=pathlib.Path(__file__).resolve().parent
class PolicyTests(unittest.TestCase):
 def prepare(self,baseline,fragment=False,conflict=False,reject=False):
  with tempfile.TemporaryDirectory() as d:
   root=pathlib.Path(d)
   paths=['system/etc/selinux/mapping','vendor/etc/selinux','system/bin','sys/fs/selinux','system/etc/vi-neshan']
   for name in paths:(root/name).mkdir(parents=True,exist_ok=True)
   policy=(ROOT/'policy.cil').read_text()+'\n'
   cil=root/'system/etc/selinux/plat_sepolicy.cil'
   original=baseline+(policy if fragment else '')
   cil.write_text(original)
   for name in ['system/etc/selinux/plat_and_mapping_sepolicy.cil.sha256','system/etc/selinux/mapping/28.0.cil','vendor/etc/selinux/plat_pub_versioned.cil','vendor/etc/selinux/vendor_sepolicy.cil']:(root/name).write_text('OEM\n')
   contexts=root/'system/etc/selinux/plat_file_contexts'
   contexts.write_text('/OEM u:object_r:system_file:s0\n'+('/other vi_neshan\n' if conflict else ''))
   (root/'sys/fs/selinux/policyvers').write_text('30\n')
   compiler=root/'system/bin/secilc';compiler.write_text('#!/bin/sh\nexit '+('1' if reject else '0')+'\n');compiler.chmod(0o755)
   script=(ROOT/'install.template.sh').read_text()
   script=script[script.index('    ns='):script.index('    base64 -d')]
   script=script.replace('@@POLICY@@',(ROOT/'policy.cil').read_text())
   for prefix in ['/system/','/vendor/','/sys/']:script=script.replace(prefix,str(root)+prefix)
   result=subprocess.run(['sh','-eu'],input=script,text=True,capture_output=True)
   self.assertEqual(cil.read_text(),original) # preflight never replaces live policy
   candidate=root/'system/etc/vi-neshan/plat.new'
   return result,candidate.read_text() if candidate.exists() else ''
 def test_different_oem_baselines_are_preserved(self):
  for baseline in ['; firmware one\n','; different firmware two\n']:
   result,candidate=self.prepare(baseline)
   self.assertEqual(result.returncode,0,result.stdout+result.stderr)
   self.assertTrue(candidate.startswith(baseline))
   self.assertEqual(candidate.count('(type vi_neshan)'),1)
 def test_legacy_reinstall_does_not_duplicate_rules(self):
  result,candidate=self.prepare('; OEM\n',fragment=True)
  self.assertEqual(result.returncode,0,result.stdout+result.stderr)
  self.assertEqual(candidate.count('(type vi_neshan)'),1)
 def test_unknown_existing_rules_are_rejected(self):
  result,_=self.prepare('(type vi_neshan)\n; unexpected\n')
  self.assertEqual(result.returncode,61)
 def test_compiler_rejection_preserves_live_policy(self):
  result,_=self.prepare('; OEM\n',reject=True)
  self.assertEqual(result.returncode,61)
 def test_conflicting_contexts_are_rejected(self):
  result,_=self.prepare('; OEM\n',conflict=True)
  self.assertEqual(result.returncode,62)
if __name__=='__main__':unittest.main()
