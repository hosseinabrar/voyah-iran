"""Stage beta by default. Bootstrap only adds channel switching to verified live files."""
from pathlib import Path
import argparse,hashlib,shutil,subprocess,sys
root=Path(__file__).resolve().parents[1]
src=root/'client/vi-remote'
parser=argparse.ArgumentParser()
parser.add_argument('channel',nargs='?',choices=('bootstrap','stable','beta'),default='beta')
channel=parser.parse_args().channel
target=root/'server/dist'/('vi-beta' if channel=='beta' else 'vi-remote')
if channel=='bootstrap':
    if hashlib.sha256((target/'precache.js').read_bytes()).hexdigest()!='b9394ca29b3a7651f38227d32d9b3f9c40411478821c8094c5eb7e9da5271f7a':
        raise ValueError('Requires exact pre-beta public build')
    for f in ('sw.js','channel.js'):
        shutil.copyfile(src/f,target/f)
    page=target/'index.html'
    page.write_text(page.read_text().replace('<meta charset="utf-8">','<meta charset="utf-8"><script src="channel.js"></script>'))
else:
    if target.exists():shutil.rmtree(target)
    shutil.copytree(src,target,ignore=shutil.ignore_patterns('artwork','tests','README*','.DS_Store'))
subprocess.run([sys.executable,str(root/'tools/prepare-web-cache.py'),str(target)],check=True)
