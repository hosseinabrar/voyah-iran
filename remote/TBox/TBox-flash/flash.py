#!/usr/bin/env python3
import argparse,ctypes,os,sys,traceback,json
from pathlib import Path
from lib.common import Log,firmware,require,ROOT,sha

def main():
    p=argparse.ArgumentParser(description='Developer C 2.2.2 conversion kit; direct SWD or USB only')
    p.add_argument('stage',choices=['mcu','mpu']);p.add_argument('--check-package',action='store_true',help='Validate/extract package without connecting to any device')
    args=p.parse_args();os.umask(0o077)
    from lib.backup import prompt_vin
    vin=None if args.check_package else prompt_vin()
    log=Log(args.stage,vin)
    try:
        require(sys.version_info>=(3,8),'Python 3.8+ required')
        require(sys.maxsize>2**32,'64-bit Python required')
        if os.name=='nt':ctypes.windll.kernel32.SetThreadExecutionState(0x80000003)
        inventory=ROOT/'package-files.json'
        if inventory.exists():
            for name,digest in json.loads(inventory.read_text()).items():
                path=ROOT/name
                require(ROOT.resolve() in path.resolve().parents,'Invalid package path')
                require(path.is_file() and sha(path)==digest,'Damaged package file: '+name)
        manifest,folder=firmware()
        if args.check_package:log.phase('package-verified-no-device-access');return 0
        log.say('Keep bench supply and cables connected. MCU first, then MPU; this tool does not install VI Remote or radio patches.')
        if args.stage=='mcu':
            from lib.mcu import flash
        else:
            from lib.mpu import flash
        flash(log,manifest,folder);return 0
    except BaseException as e:
        failed=log.state.get('status');log.phase('failed',failed_stage=failed,error=str(e))
        log.say(traceback.format_exc());log.say('STOP. Preserve this run folder. Do not retry a partially completed flash blindly.');return 1
    finally:
        if os.name=='nt':ctypes.windll.kernel32.SetThreadExecutionState(0x80000000)
        log.say('Log folder: '+str(log.path));log.file.close()
if __name__=='__main__':sys.exit(main())
