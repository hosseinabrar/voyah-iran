"""Generate private, ignored build input. Never package the root file itself."""
from pathlib import Path
import argparse, os, secrets, stat
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('--root',required=True,type=Path)
a=p.parse_args()
mode=a.root.lstat().st_mode
if not stat.S_ISREG(mode) or mode & 0o077:raise SystemExit('Storage root must be a private regular file')
root=a.root.read_bytes()
if len(root)!=32:raise SystemExit('Invalid storage root')
# Independently randomized shares keep the root bytes out of literal byte scans;
# garble further obfuscates the reconstruction. This is not hardware protection.
left=secrets.token_bytes(32);right=bytes(x^y for x,y in zip(root,left))
arr=lambda b:','.join(str(v) for v in b)
text='''//go:build vi_storage_root

// Generated private build input; do not commit or distribute this source.
package telemetry
func init(){storageRoot=func()[]byte{
 a:=[32]byte{%s};b:=[32]byte{%s};out:=make([]byte,32)
 for i:=range out{out[i]=a[i]^b[i]};clear(a[:]);clear(b[:]);return out
}}
'''%(arr(left),arr(right))
dest=Path(__file__).resolve().parents[3]/'internal/telemetry/storage_root_generated.go'
fd=os.open(str(dest),os.O_WRONLY|os.O_CREAT|os.O_TRUNC,0o600)
with os.fdopen(fd,'w') as f:f.write(text)
os.chmod(dest,0o600)
