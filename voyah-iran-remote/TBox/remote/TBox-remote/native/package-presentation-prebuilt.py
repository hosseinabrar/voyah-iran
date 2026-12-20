"""Prepare IVI presentation binaries offline for the common USB/HU installer."""
import os,tempfile
from pathlib import Path
import hashlib,json
from presentation_patch import patch
BOX=Path(__file__).resolve().parents[1]
WORK=Path(os.environ.get('VI_TBOX_INPUT_ROOT', BOX/'build-inputs/sources'))
SOURCES={'2.0.7':WORK/'tbox-signal-live-20261204/ivi-x','2.2.2':WORK/'charge-live-20261127/ivi'}
def build():
 profiles={}
 for version,source in SOURCES.items():
  with tempfile.TemporaryDirectory() as work:
   b,_=patch(source.read_bytes(),version,Path(work))
  name='ivi-'+version+'.bin';(BOX/'telemetry-payload'/name).write_bytes(b)
  profiles[version]={'file':name,'sha256':hashlib.sha256(b).hexdigest()}
 (BOX/'telemetry-payload/ivi-prebuilt.json').write_text(json.dumps(profiles,indent=2)+'\n')
if __name__=='__main__':build()
