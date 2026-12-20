"""Build-time only. Retain readable sources in Git; emit an encrypted Go carrier."""
from pathlib import Path
import gzip,json,subprocess,tarfile,hashlib
BOX=Path(__file__).resolve().parents[1]
ENTRIES={'r01':'vns-control.py','r02':'vns-battery.py','r03':'sms-runtime.py','r04':'sms-pdu.py','r05':'location-read.py','r06':'radio-apply.py'}
MODULES=['control_engine','control_parameters','climate_commands','mpu_auth','x_state']
def generate():
    modules={n:(BOX/'telemetry-payload'/ (n+'.py')).read_text() for n in MODULES}
    old=" with open(os.path.join(os.path.dirname(__file__),'control-plans.json')) as f:plans=json.load(f)"
    assert old in modules['control_engine']
    modules['control_engine']=modules['control_engine'].replace(old," from _rdata import plans")
    body=json.dumps({'entries':{n:(BOX/'telemetry-payload'/f).read_text() for n,f in ENTRIES.items()},'modules':modules,'plans':json.loads((BOX/'telemetry-payload/control-plans.json').read_text())},ensure_ascii=True).encode()
    # Use the project Go crypto implementation, no new Python dependency.
    raw=gzip.compress(body,mtime=0)
    result=subprocess.check_output(['go','run','./TBox/remote/TBox-remote/build-tools/runtime-seal'],input=raw,cwd=BOX.parents[2])
    sealed=json.loads(result)
    inventory={}
    with tarfile.open(BOX/'telemetry-payload/python-runtime.tar.gz') as tar:
        for member in tar:
            if member.isfile(): inventory[member.name]={'hash':hashlib.sha256(tar.extractfile(member).read()).hexdigest()}
            elif member.issym(): inventory[member.name]={'link':member.linkname}
            elif not member.isdir(): raise ValueError('unsupported runtime archive member')
    out=BOX/'telemetry-runtime/carrier_generated.go'
    out.write_text('package main\nfunc init(){\nprotectedKey='+json.dumps(sealed['key'])+'\nprotectedBody='+json.dumps(sealed['body'])+'\nloader='+json.dumps((BOX/'telemetry-runtime/loader.py').read_text())+'\nruntimeInventory='+json.dumps(json.dumps(inventory))+'\n}\n')
if __name__=='__main__':generate()
