"""Compile declarative OEM tables only. No Python source or bytecode in output."""
from pathlib import Path
import sys,json,runpy,gzip,base64
BOX=Path(__file__).resolve().parents[1]
sys.path.insert(0,str(BOX/'telemetry-payload'))
x=runpy.run_path(str(BOX/'telemetry-payload/x_state.py'))
data={'plans':json.loads((BOX/'telemetry-payload/control-plans.json').read_text()),'signals':x['SIGNALS'],'public':x['PUBLIC_SIGNALS'],'markers':x['MARKERS'],'bounds':x['PUBLIC_BOUNDS']}
encoded=base64.b64encode(gzip.compress(json.dumps(data,separators=(',',':'),ensure_ascii=True).encode(),mtime=0)).decode()
p=BOX.parents[1]/'internal/vehicle/data_generated.go'
p.write_text('package vehicle\nfunc init(){compiledData='+json.dumps(encoded)+'}\n')
