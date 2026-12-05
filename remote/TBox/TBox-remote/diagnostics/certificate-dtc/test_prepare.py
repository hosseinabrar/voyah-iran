import unittest
from prepare import prepare
class Prepare(unittest.TestCase):
 def test_only_certificate_disabled(self):
  for code in ('B244342','A44342'):
   raw=('<DTCs>\r\n<Item name="Digital_Certificate_Usage_Failure" code="'+code+'" index="26" enable="true"/>\r\n<Item name="Other" code="B244457" index="27" enable="true"/>\r\n</DTCs>').encode()
   self.assertEqual(prepare(raw),raw.replace(b'enable="true"',b'enable="false"',1))
 def test_unknown_or_ambiguous_refused(self):
  entry=b'<Item name="Digital_Certificate_Usage_Failure" code="B244342" index="26" enable="true"/>'
  for raw in [b'<DTCs/>',b'<DTCs>'+entry+entry+b'</DTCs>',b'<DTCs>'+entry.replace(b'26',b'27')+b'</DTCs>']:
   with self.assertRaises(ValueError):prepare(raw)
if __name__=='__main__':unittest.main()
