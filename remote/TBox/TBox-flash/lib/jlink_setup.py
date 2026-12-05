"""Use vendor-installed J-Link; never update probe firmware automatically."""
import ctypes, os, platform, subprocess, urllib.request, shutil
from pathlib import Path
from .common import ROOT, Stop, require, run
DOWNLOAD='https://www.segger.com/downloads/jlink/'
def locate():
    roots=[Path('/Applications/SEGGER'),Path.home()/'Applications/SEGGER']
    if os.name=='nt':roots=[Path(os.environ.get(k,''))/'SEGGER' for k in ('ProgramFiles','ProgramFiles(x86)','LOCALAPPDATA') if os.environ.get(k)]
    # Also support a vendor installation unpacked by the developer, on both OSes.
    if os.environ.get('JLINK_PATH'):roots.insert(0,Path(os.environ['JLINK_PATH']).expanduser())
    commander=shutil.which('JLink.exe' if os.name=='nt' else 'JLinkExe')
    if commander:roots.append(Path(commander).resolve().parent)
    names=['JLink_x64.dll'] if os.name=='nt' else ['libjlinkarm.dylib']
    # pathlib does not recurse into version-directory symlinks.
    linked=[p.resolve() for r in roots if r.is_dir() for p in r.iterdir() if p.is_symlink() and p.is_dir()]
    return list(dict.fromkeys(p for r in roots+linked if r.is_dir() for n in names for p in r.rglob(n)))
def ensure(log):
    paths=locate()
    if not paths:
        log.say('J-Link software missing; trying official installer. OS administrator approval/license UI may appear.')
        cache=ROOT/'.cache';cache.mkdir(exist_ok=True)
        name='JLink_Windows_x86_64.exe' if os.name=='nt' else 'JLink_MacOSX_universal.pkg'
        dest=cache/name
        try:
            req=urllib.request.Request('https://www.segger.com/downloads/jlink/'+name,headers={'User-Agent':'Mozilla/5.0'})
            with urllib.request.urlopen(req,timeout=60) as response, dest.open('wb') as f:
                require('text/html' not in response.headers.get('Content-Type','').lower(),
                        'SEGGER returned its download/license page instead of an installer; install from '+DOWNLOAD)
                while True:
                    b=response.read(1024*1024)
                    if not b:break
                    f.write(b)
            with dest.open('rb') as f:magic=f.read(4)
            require(magic.startswith(b'MZ') if os.name=='nt' else magic==b'xar!',
                    'SEGGER response is not an installer; download manually from '+DOWNLOAD)
            if os.name=='nt':
                # Authenticode validation before executing a downloaded installer.
                script="$s=Get-AuthenticodeSignature -LiteralPath '"+str(dest).replace("'","''")+"'; if($s.Status -ne 'Valid' -or $s.SignerCertificate.Subject -notmatch 'SEGGER'){exit 1}; $p=Start-Process -FilePath '"+str(dest).replace("'","''")+"' -Verb RunAs -Wait -PassThru; exit $p.ExitCode"
                run(['powershell','-NoProfile','-Command',script],timeout=600,log=log)
            else:
                signature=run(['pkgutil','--check-signature',dest],log=log)
                require('SEGGER' in signature and 'signed by a certificate trusted' in signature,'Untrusted SEGGER package')
                # Launch normal installer; do not silently accept vendor licensing.
                run(['open','-W',dest],timeout=900,log=log)
        except Exception as e:
            dest.unlink(missing_ok=True)
            raise Stop('J-Link automatic installation failed: %s\nInstall manually (include USB driver on Windows): %s'%(e,DOWNLOAD))
        paths=locate()
    for p in sorted(paths,reverse=True):
        try:
            if os.name=='nt':os.add_dll_directory(str(p.parent))
            lib=ctypes.CDLL(str(p));log.say('J-Link library: '+str(p));return lib
        except OSError:continue
    raise Stop('No compatible J-Link library. Use 64-bit Python and matching J-Link Software: '+DOWNLOAD)
