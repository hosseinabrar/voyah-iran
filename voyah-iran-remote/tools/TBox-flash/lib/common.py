"""Shared, fail-closed host plumbing. No hardware activity at import time."""
import hashlib, io, json, os, re, subprocess, time, zipfile
from pathlib import Path
ROOT = Path(__file__).resolve().parents[1]
PACKAGE_SHA = '544c44d7a13040613b058558a41e9f32cebf55d47e4bdb76d11989b615d28338'
class Stop(RuntimeError): pass
def require(ok, message):
    if not ok: raise Stop(message)
def sha(path):
    h=hashlib.sha256()
    with open(path,'rb') as f:
        for b in iter(lambda:f.read(1024*1024),b''): h.update(b)
    return h.hexdigest()
def save_json(path, value):
    tmp=path.with_suffix('.new');tmp.write_text(json.dumps(value,indent=2)+'\n');os.replace(tmp,path)
class Log:
    def __init__(self, mode, vin=None):
        self.vehicle_path=ROOT/vin if vin else ROOT/'.cache'
        self.backup_path=self.vehicle_path/'backup'
        self.path=self.vehicle_path/'logs'/(time.strftime('%Y%m%d-%H%M%S')+'-'+mode+'-'+str(os.getpid()))
        self.path.mkdir(parents=True,mode=0o700)
        self.file=(self.path/'operation.log').open('a',encoding='utf-8')
        self.state={'mode':mode,'status':'preflight'};self.phase('preflight')
    def say(self, text):
        text=time.strftime('%H:%M:%S ')+str(text);print(text,flush=True);self.file.write(text+'\n');self.file.flush()
    def phase(self, status, **data):
        self.state.update(status=status,**data);save_json(self.path/'result.json',self.state);self.say(status)
def run(args, timeout=60, log=None):
    p=subprocess.run([str(x) for x in args],capture_output=True,timeout=timeout)
    out=p.stdout.decode('utf-8','replace');err=p.stderr.decode('utf-8','replace')
    if log:
        log.say('command: '+' '.join(str(x) for x in args))
        if out.strip(): log.say(out.strip())
        if err.strip(): log.say(err.strip())
    require(p.returncode==0,'Command failed (%s): %s\n%s'%(p.returncode,args[0],err[-2000:]))
    return out

def firmware():
    m=json.loads((ROOT/'firmware/manifest.json').read_text())
    p=ROOT/'firmware'/m['package']['file']
    require(sha(p)==PACKAGE_SHA,'Official C package hash mismatch')
    # Only validated members, never archive.extractall with uncontrolled paths.
    out=ROOT/'firmware/images';out.mkdir(exist_ok=True)
    with zipfile.ZipFile(p) as z:
        with zipfile.ZipFile(io.BytesIO(z.read('mpu.zip'))) as inner:
            for x in m['mpu']:
                require(re.fullmatch(r'[a-z0-9_.]+',x['file']) is not None,'Bad image name')
                b=inner.read(x['file']);require(len(b)==x['size'] and hashlib.sha256(b).hexdigest()==x['sha256'],'MPU image mismatch')
                target=out/x['file']
                if not target.exists() or sha(target)!=x['sha256']:target.write_bytes(b)
        with zipfile.ZipFile(io.BytesIO(z.read('mcu.zip'))) as inner:
            for x in m['mcu']:
                name='UartBT' if x['address']=='0x10000000' else 'App'
                b=inner.read(name+'/block0.bin');require(len(b)==x['size'] and hashlib.sha256(b).hexdigest()==x['sha256'],'MCU image mismatch')
                (out/x['file']).write_bytes(b)
    return m,out

def parse_mtd(text):
    result={}
    for i,size,erase,name in re.findall(r'mtd(\d+): ([0-9a-f]+) ([0-9a-f]+) "([^"]+)"',text):
        require(name not in result,'Duplicate partition');result[name]={'index':int(i),'size':int(size,16),'erase':int(erase,16)}
    require(result,'No MTD layout');return result

def target_plan(layout, active, images):
    require(active in (33,37),'Unknown active root; refusing flash')
    target=1 if active==33 else 0;suffix='_b' if target else ''
    require(layout.get('system',{}).get('index')==33 and layout.get('system_b',{}).get('index')==37,'Unsupported partition layout')
    expected={'hsm_os':'hsm_os.img','bl2':'bl2.img','tee':'tee.img','bl33':'bl33.img','spm':'spmfw.img','mcupm':'mcupm.img','sspm':'sspm.img','dpm':'dpm.img','md1img':'md1img.img','md1dsp':'md1dsp.img','medmcu':'medmcu.img','boot':'boot.img','system':'system.img','appfwk':'appfwk.ubi'}
    require({x['partition']:x['file'] for x in images}==expected,'Unexpected flash target set')
    result=[]
    for x in images:
        name=x['partition']+suffix
        require(name in layout and x['size']<=layout[name]['size'],'Missing/small target '+name)
        require(name not in ('nvdata','nvram','protect','protect_b','secdata','userdata'),'Identity write forbidden')
        result.append(dict(x,target=name))
    require(len(result)==14 and len({x['target'] for x in result})==14,'Incomplete flash plan')
    return target,result
