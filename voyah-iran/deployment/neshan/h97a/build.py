#!/usr/bin/env python3
"""Build with Zig 0.13.0; embed the shared installer payload for Windows/macOS/PS."""
import argparse, base64, hashlib, subprocess
from pathlib import Path
p=argparse.ArgumentParser();p.add_argument('--zig',required=True);a=p.parse_args()
root=Path(__file__).resolve().parent
subprocess.run([a.zig,'cc','-target','aarch64-linux-musl','-static','-Os','-s','-Wall','-Wextra','-Werror','-o',str(root/'vi-neshan-run'),str(root/'supervisor.c')],check=True)
data=(root/'vi-neshan-run').read_bytes()
block=(root/'install.template.sh').read_text().replace('@@POLICY@@',(root/'policy.cil').read_text()).replace('@@NATIVE@@',base64.encodebytes(data).decode().strip()).replace('@@SHA@@',hashlib.sha256(data).hexdigest())
(root/'install.generated.sh').write_text('#!/system/bin/sh\nset -eu\ndest=/data/local/tmp/voyahiran-bridge\n'+block)
install=root.parents[1]/'install-bridge.sh'
s=install.read_text();start='# BEGIN H97A_NESHAN_RUNTIME';end='# END H97A_NESHAN_RUNTIME'
if start in s:s=s[:s.index(start)]+s[s.index(end)+len(end):]
marker='# The app writes its own private credential.'
s=s.replace(marker,block+'\n'+marker)
install.write_text(s)
