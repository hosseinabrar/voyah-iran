"""No vehicle access: charge confirmation, cleanup and process timeout regression tests."""
import importlib.util
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location('battery', Path(__file__).parents[1] / 'telemetry-payload/vns-battery.py')
battery = importlib.util.module_from_spec(spec)
spec.loader.exec_module(battery)

class ReserveTests(unittest.TestCase):
    def test_installed_x_and_c_signal_names(self):
        for literal,expected in [(b'tbox_ChargeSetEnable','tbox_ChargeSetEnable'),
                                 (b'tbox_ChargeSetEnable_0x7E_1','tbox_ChargeSetEnable_0x7E_1')]:
            with patch.object(battery,'_charge_names',{literal}):
                self.assertEqual(battery.charge_signal_name('tbox_ChargeSetEnable'),expected)
        with patch.object(battery,'_charge_names',set()):
            with self.assertRaises(RuntimeError):battery.charge_signal_name('tbox_ChargeSetEnable')

    def exercise(self, confirm=True, busy=False, write_error=False):
        clock = [1000.0]
        writes = []
        def call(method, *args):
            if method == 'get_charge_signal':
                return 'd 1' if busy else 'd 0'
            writes.append((args[-2], args[-1]))
            if write_error and args[-2:] == ('tbox_ChargeSetEnable', '1'):
                raise RuntimeError('lost reply')
            return 'i 0'
        with tempfile.TemporaryFile(mode='w+') as lock:
            def opened(path, *args):
                if path.endswith('.lock'): return lock
                return io.StringIO(json.dumps({'values': {'chargeLimit': 85 if confirm else 90}, 'fieldTimes': {'chargeLimit': clock[0]*1000}}))
            with patch.object(battery, 'open', opened, create=True), patch.object(battery, 'reserve_call', call), patch.object(battery.time, 'time', lambda: clock[0]), patch.object(battery.time, 'sleep', lambda n: clock.__setitem__(0,clock[0]+n)):
                try:
                    result=battery.reserve_apply({'deadline':1005500},[('tbox_MaxChargeSOCSet',85)],{'chargeLimit':85})
                except RuntimeError:
                    result=None
        return result,writes,clock[0]

    def test_confirmed_and_cleared(self):
        result,writes,_=self.exercise()
        self.assertEqual(result['observed']['chargeLimit'],85)
        self.assertEqual(writes,[('tbox_MaxChargeSOCSet','85'),('tbox_ChargeSetEnable','1'),('tbox_ChargeSetEnable','0')])

    def test_transport_success_without_feedback_fails_and_clears(self):
        result,writes,end=self.exercise(confirm=False)
        self.assertIsNone(result)
        self.assertEqual(writes[-1],('tbox_ChargeSetEnable','0'))
        self.assertLess(end,1005.5)

    def test_lost_enable_reply_still_clears(self):
        result,writes,_=self.exercise(write_error=True)
        self.assertIsNone(result)
        self.assertEqual(writes[-1],('tbox_ChargeSetEnable','0'))

    def test_busy_does_not_write(self):
        result,writes,_=self.exercise(busy=True)
        self.assertIsNone(result)
        self.assertEqual(writes,[])

    def test_all_roms_use_service_before_native_hash_lookup(self):
        with patch.object(battery.sys,'argv',['vns-battery']), patch.object(battery.sys,'stdin',io.StringIO(json.dumps({'action':'limit','percent':85,'deadline':int(time.time()*1000)+5500}))), patch.object(battery,'reserve_limit',return_value={'status':'accepted'}) as reserve, patch.object(battery,'digest',side_effect=AssertionError('unexpected ROM hash gate')):
            self.assertEqual(battery.run()['status'],'accepted')
            reserve.assert_called_once()

    def test_schedule_plan_overnight_and_noon(self):
        changes,expected=battery.schedule_plan({'enabled':True,'start':'23:05','end':'12:30'})
        values=dict(changes)
        self.assertEqual(values['tbox_ChargeFormSet'],2)
        self.assertEqual(values['tbox_ChargeStartTimeHour'],11)
        self.assertEqual(values['tbox_ChargeStartTimeHalfDay'],1)
        self.assertEqual(values['tbox_ChargeEndTimeHour'],12)
        self.assertEqual(values['tbox_ChargeEndTimeHalfDay'],1)
        self.assertEqual(expected['chargeStart'],'23:05')
        changes,expected=battery.schedule_plan({'enabled':False})
        self.assertEqual(dict(changes)['tbox_ChargeFormSet'],1)
        self.assertEqual(expected,{'chargeScheduled':False,'chargeForm':1})

    def test_invalid_time_before_any_write(self):
        for start,end in [('24:00','07:00'),('23:60','07:00'),('07:00','07:00'),('0:05','12:00')]:
            with self.assertRaises(ValueError):battery.schedule_plan({'enabled':True,'start':start,'end':end})

    def test_limit_restores_existing_schedule_after_oem_sync(self):
        q={'percent':85,'deadline':1006500,'settings':{'chargeScheduled':True,'chargeStart':'00:05','chargeEnd':'12:30'}}
        calls=[]
        with patch.object(battery,'reserve_apply',side_effect=lambda q,c,e:calls.append((c,e)) or {'status':'confirmed'}):
            battery.reserve_limit(q)
        self.assertEqual(len(calls),2)
        self.assertEqual(calls[0][1],{'chargeLimit':85})
        self.assertEqual(calls[1][1],{'chargeLimit':85,'chargeScheduled':True,'chargeForm':2,'chargeStart':'00:05','chargeEnd':'12:30'})

    def test_hung_bus_process_is_killed(self):
        popen=subprocess.Popen
        def stalled(*args,**kwargs):
            return popen([sys.executable,'-c','import time; time.sleep(30)'],**kwargs)
        started=time.monotonic()
        with patch.dict(battery.os.environ,{'VI_OEM_BUS_ADDRESS':'test'}), patch.object(battery.subprocess,'Popen',stalled):
            with self.assertRaises(RuntimeError):battery.reserve_call('get_charge_info')
        self.assertLess(time.monotonic()-started,2)

if __name__=='__main__':unittest.main()
