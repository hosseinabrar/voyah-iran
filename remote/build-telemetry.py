"""Build shared telemetry binaries; no connected-device or deployment actions."""
from pathlib import Path
import hashlib,os,subprocess,sys
root=Path(__file__).resolve().parent
box=root/'TBox/TBox-remote'
# One build/signing path keeps APK and USB packages on the same version.
subprocess.run([sys.executable,str(box/'build-release.py')],check=True)

# Release PWA excludes full-resolution artwork sources and authoring tools.
import shutil
subprocess.run([sys.executable,str(root/'tools/prepare-web-cache.py')],check=True)
web=root/'client/vi-remote'
destination=root/'server/dist/vi-remote'
if destination.exists(): shutil.rmtree(destination)
shutil.copytree(web,destination,ignore=shutil.ignore_patterns('artwork','tests','README*'))
subprocess.run(['go','build','-trimpath','-ldflags=-s -w','-o',str(root/'server/dist/remote-gateway'),'./server'],cwd=root,env={**os.environ,'CGO_ENABLED':'0','GOOS':'linux','GOARCH':'amd64'},check=True)
