"""Package known radio replacements; never writes partitions or connects to a car.

The C partition executor is intentionally separate from ordinary file replacement.
This archive contains no guessed active-slot numbers, device keys or calibration.
"""
import os
from pathlib import Path
import gzip
import hashlib
import io
import json
import tarfile

BOX=Path(__file__).resolve().parents[1]
WORK=Path(os.environ.get('VI_TBOX_INPUT_ROOT', BOX/'build-inputs/sources'))
X=BOX.parents[1]/'antenna/TBox-antenna/payload'
NAMES=('install.sh','preflight.sh','bootstrap.sh','connect.sh','rollback.sh',
       'reconcile.sh','TBox-network.timer','TBox-network.service','common.sh','uninstall.sh','TBox-antenna.service','apns.tsv','apn-override',
       'hrild-signal','libvendor-ril-test.so','SHA256SUMS','after-stop.sh',
       'https-probe','iran-apns-source.json','status.sh','dns-override')
C={
    'md1img':('X-md1img.img.raw','3104bf11bdb6688956d83e88d228b219d94f6d17a42793582403a5eb1a7a9440'),
    'md1dsp':('X-md1dsp.img.raw','acb63e0bc1af3bbd884520e7f04a689f9f3bab1b108ce4aec1b627e592b3f9d1'),
}

def checked_bytes(data,digest,name):
    if hashlib.sha256(data).hexdigest()==digest:return data
    normalized=data.replace(b'\r\n',b'\n')
    if hashlib.sha256(normalized).hexdigest()==digest:return normalized
    raise ValueError('X radio payload checksum: '+name)


def build():
    files={}
    for name in NAMES:files['2.0.7/'+name]=(X/name).read_bytes()
    files['2.0.7/SHA256SUMS']=b'\n'.join(files['2.0.7/SHA256SUMS'].splitlines())+b'\n'
    # Do not ship a stale checksum list with modified lifecycle scripts.
    for line in files['2.0.7/SHA256SUMS'].decode().splitlines():
        digest,name=line.split(None,1)
        data=checked_bytes((X/name).read_bytes(),digest,name)
        if '2.0.7/'+name in files:files['2.0.7/'+name]=data
    profile={'2.0.7':{'kind':'persistent-file-overlay'},'2.2.2':{'kind':'modem-dsp-partitions','images':[]}}
    for partition,(name,expected) in C.items():
        data=(WORK/'tbox-radio-repair-20261114'/name).read_bytes()
        if hashlib.sha256(data).hexdigest()!=expected:raise ValueError('C radio input mismatch: '+partition)
        entry='2.2.2/'+partition+'.img'
        files[entry]=data
        profile['2.2.2']['images'].append({'partition':partition,'file':entry,'sha256':expected,'size':len(data)})
    files['profiles.json']=(json.dumps(profile,indent=2)+'\n').encode()
    buffer=io.BytesIO()
    with tarfile.open(fileobj=buffer,mode='w') as archive:
        for name,data in sorted(files.items()):
            info=tarfile.TarInfo(name);info.size=len(data);info.mode=0o600
            archive.addfile(info,io.BytesIO(data))
    (BOX/'telemetry-payload/radio-prebuilt.tar.gz').write_bytes(gzip.compress(buffer.getvalue(),mtime=0))

if __name__=='__main__':build()
