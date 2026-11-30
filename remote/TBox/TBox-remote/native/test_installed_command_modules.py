"""Check the actual installer copy set, not merely payload checksum coverage."""
from pathlib import Path
import re, shutil, subprocess, sys, tempfile
payload=Path(__file__).resolve().parents[1]/'telemetry-payload'
script=(payload/'install.sh').read_text()
files=re.search(r'for f in (.+?); do\n vi_replace',script).group(1).split()
with tempfile.TemporaryDirectory() as staging:
 for name in files:
  if name.endswith('.py'):shutil.copy2(payload/name,Path(staging)/name)
 subprocess.run([sys.executable,'-I','-c',
  'import sys;sys.path.insert(0,sys.argv[1]);import control_engine,control_parameters,climate_commands,mpu_auth,x_state',staging],check=True)
assert 'Command runtime import check failed' in script
print('PASS installed command module dependency closure and installation preflight')
