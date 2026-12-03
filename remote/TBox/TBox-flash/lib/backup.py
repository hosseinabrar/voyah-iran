"""Small, VIN-scoped, immutable original backups. No hardware access."""
import gzip, hashlib, json, os, re, shutil
from pathlib import Path
from .common import require, save_json, sha

def normalize_vin(value):
    value=value.strip().upper()
    require(re.fullmatch(r'[A-HJ-NPR-Z0-9]{17}',value) is not None,
            'VIN must contain 17 letters/digits (no I, O or Q).')
    return value

def prompt_vin():
    while True:
        value=input('Enter vehicle VIN (17 characters): ')
        try:return normalize_vin(value)
        except RuntimeError as e:print(e)

class Backup:
    def __init__(self, folder, identity=None):
        self.folder=Path(folder);self.folder.mkdir(parents=True,exist_ok=True,mode=0o700)
        self.manifest=self.folder/'manifest.private.json'
        self.data=json.loads(self.manifest.read_text()) if self.manifest.exists() else {'files':{}}
        if identity:
            require(self.data.get('identity',identity)==identity,'VIN folder belongs to a different TBox; refusing to mix backups')
            self.data['identity']=identity
            save_json(self.manifest,self.data)
    def existing(self,name):
        dest=self.folder/(name+'.private.gz');entry=self.data['files'].get(name)
        require(not dest.exists() or entry is not None,'Backup has no integrity record: '+name)
        if not dest.exists():return False
        require(sha(dest)==entry['compressed_sha256'],'Damaged backup: '+name)
        h=hashlib.sha256();size=0
        with gzip.open(dest,'rb') as f:
            for block in iter(lambda:f.read(1024*1024),b''):h.update(block);size+=len(block)
        require(size==entry['size'] and h.hexdigest()==entry['sha256'],'Invalid backup content: '+name)
        return True
    def file(self,name,source):
        require(re.fullmatch(r'[a-z0-9_-]+',name) is not None,'Invalid backup name')
        if self.existing(name):return
        source=Path(source);dest=self.folder/(name+'.private.gz');tmp=dest.with_suffix('.partial')
        with source.open('rb') as src, gzip.open(tmp,'wb',compresslevel=6) as out:shutil.copyfileobj(src,out)
        self.data['files'][name]={'size':source.stat().st_size,'sha256':sha(source),'compressed_sha256':sha(tmp)}
        save_json(self.manifest,self.data);os.replace(tmp,dest)
        self.existing(name)
    def bytes(self,name,data):
        if self.existing(name):return
        tmp=self.folder/(name+'.pending')
        try:
            tmp.write_bytes(data);self.file(name,tmp)
        finally:tmp.unlink(missing_ok=True)
