# -*- coding: utf-8 -*-
#!/usr/bin/env python3
"""Compile audited OEM atoms; run explicitly, not on the vehicle. No CAN transmission."""
import hashlib, json, re, xml.etree.ElementTree as E
from pathlib import Path
repo=Path(__file__).resolve().parents[5]
archive=repo.parent/'work'
out=repo/'voyah-iran-remote/TBox/remote/TBox-remote/telemetry-payload/control-plans.json'
profiles={
 'Official-C-2.2.2':archive/'tbox-official-c222-mpu-20261128/control-profile',
 'VT-C':archive/'tbox-firmware-audit/voyah-tweaks-2.2.2vtr1.9/extracted/appfwk.ubi',
 'C':archive/'tbox-russian-x-c-auth-audit/C',
 'Original-X':archive/'tbox-russian-x-c-auth-audit/Original-X',
 'Russian-X':archive/'tbox-russian-x-c-auth-audit/Russian-X'}
labels={'search_stop':'توقف یافتن خودرو','search_start_horn':'یافتن خودرو','pic_dvr':'عکس دوربین 1','pic_roa':'عکس دوربین 2','pic_dms':'عکس دوربین 3','hazard_off':'فلاشر خاموش','hazard_on':'فلاشر روشن','win_close':'بستن شیشه‌ها','win_open':'باز کردن شیشه‌ها','win_vent':'تهویه شیشه‌ها','roof_close':'بستن سانروف','roof_open':'باز کردن سانروف','roof_vent':'تهویه سانروف','door_lock':'قفل درها','door_unlock':'باز کردن قفل','tailgate_close':'بستن صندوق','tailgate_open':'باز کردن صندوق','power_on':'فعال کردن خودرو','power_off_force':'خاموش کردن خودرو','eng_start':'روشن کردن موتور','authorized_eng_start':'اجازه روشن شدن موتور','start_permit':'اجازه استارت','start_forbid':'ممنوع کردن استارت','sentry_on':'نگهبان روشن','sentry_off':'نگهبان خاموش','shade_close':'بستن پرده سانروف'}
# Command extensions are handled by control_parameters.py and the durable scheduler.
special={1:'یافتن خودرو',32:'گرم‌کن صندلی',33:'تهویه زمان‌بندی‌شده',35:'موتور',39:'مجوز استارت',48:'سرمایش',49:'گرمایش',51:'دستیار پارک',52:'آماده‌سازی سفر'}
signal_aliases={}
def canon(s):
 key=re.sub(r"_0x[0-9a-fA-F]+_[0-9]+$","",s)
 return signal_aliases.get(key,key)
def conditions(e):
 return [dict(c.attrib,items=[dict(i.attrib,signal=canon(i.get("signal"))) for i in c]) for c in e] if e is not None else []
result=[]
for profile,root in profiles.items():
 # Original-X XML names a different DCU/PDCM schema than its bundled DBC.
 # Explicit reviewed equivalents only; never case-fold arbitrary signal names.
 signal_aliases={}
 if profile=='Original-X':
  signal_aliases.update({
   'PDCM_DriveReady':'vcu_driveReady',
   'BCM_CentralLockSts':'bcm_doorFLLockSts',
   'BCM_LeftTurnLampSts':'bcm_leftTurnLampSts',
   'BCM_RightTurnLampSts':'bcm_rightTurnLampSts',
   'srm_srPosition':'bcm_sunroofSts','ssm_ssPosition':'bcm_sunshadeSts',
   'SCU_F_DrSeatHeatSts':'dscu_fsvh_drSeatHeatSts',
   'SCU_F_passSeatHeatSts':'dscu_fsvh_passSeatHeatSts',
   'SCU_F_DrSeatVentSts':'dscu_fsvh_drSeatVentSts',
   'SCU_F_passSeatVentSts':'dscu_fsvh_passSeatVentSts',
   'SCU_RL_RLSeatHeatSts':'dscu_RLseatHeatSts',
   'SCU_RR_RRSeatHeatSts':'dscu_RRseatHeatSts',
   'AC_FrOnOffSts':'ac_systemOnOffSts'})
  for xml_side,dbc_side in [('FL','LF'),('FR','RF'),('RL','LR'),('RR','RR')]:
   signal_aliases['Tbox_remoteWin'+xml_side+'CtrlRqst']='tbox_remoteWin'+dbc_side+'CtrlRqst'
   signal_aliases['DCU_'+xml_side+'_'+xml_side+'WindowStatus']='bcm_window'+dbc_side+'Sts'
   signal_aliases['DCU_'+xml_side+'_'+xml_side+'WindowHorizontalSts']='BCM_'+xml_side+'WindowHorizontalSts'
 cmd=next(root.rglob('control_command.xml')); atoms=cmd.with_name('control_atoms.xml'); dbc=root/'etc/vns/dbc/can-in.xml'
 aroot=E.parse(atoms).getroot(); signals={}
 for ch in E.parse(dbc).getroot().findall('channel'):
  for m in ch.findall('message'):
   for sig in m.findall('signal'):
    signals[canon(sig.get('name'))]=(int(m.get('id'),16),int(ch.get('index')),sig.attrib)
 plans={}
 for a in aroot:
  data=a.find('data'); frames=[]; dynamic=[]; reason=''
  if data is None:continue
  for can in data.findall('can'):
   grouped={};masks={}
   for sig in can.findall('signal'):
    if sig.get('value')=='dynamic_can':
     key=canon(sig.get('name'))
     if key not in signals:reason='signal_unavailable';continue
     mid,ch,sch=signals[key]
     dynamic.append(dict(name=key,id=mid,channel=ch,start=int(sch['startbit'])-1,bits=int(sch['bitlen']),factor=float(sch.get('factor',1)),offset=float(sch.get('offset',0)),count=int(can.get('count')),interval=int(data.get('interval'))))
     continue
    if canon(sig.get('name')) not in signals:reason='signal_unavailable';continue
    mid,ch,s=signals[canon(sig.get('name'))]; bits=int(s['bitlen']); start=int(s['startbit'])-1
    raw=(float(sig.get('value'))-float(s.get('offset',0)))/float(s.get('factor',1))
    if raw!=int(raw) or not 0<=raw<2**bits or start+bits>64:reason='encoding_unavailable';continue
    value=grouped.get((mid,ch),0);value|=int(raw)<<start;grouped[mid,ch]=value;masks[mid,ch]=masks.get((mid,ch),0)|((2**bits-1)<<start)
   for (mid,ch),v in grouped.items():frames.append(dict(id=mid,channel=ch,count=int(can.get('count')),interval=int(data.get('interval')),data=list(v.to_bytes(8,'little')),mask=list(masks[mid,ch].to_bytes(8,'little'))))
   if can.get('checksum','false')!='false' or int(can.get('clear_count','0')):reason='encoding_unavailable'
  plans[a.get('name')]=dict(pre=conditions(a.find('precondition')),execute=conditions(a.find('exec_condition')),result=conditions(a.find('result')),timeout=int(a.find('result').get('timeout')),auth=data.get('pipes')=='true',frames=frames,dynamic=dynamic,unsupported=reason)
 commands=[]
 for c in E.parse(cmd).getroot():
  typ,param=int(c.get('type')),int(c.get('parameter')); steps=[dict(x.attrib) for x in c.findall('./atom_items/atom_item')]; names=[s['name'] for s in steps]; reason=''
  if not steps:continue
  if any(plans.get(n,{}).get('unsupported','missing_atom') for n in names):reason='profile_unavailable'
  label=labels.get(names[0]) if len(names)==1 or typ in (1,8,9,10,11,5) else None
  if typ==32:
   seat='راننده' if param%4096//256==1 else 'سرنشین'; level=param%256
   label=('خاموش کردن گرم‌کن '+seat) if level==0 else 'گرم‌کن '+seat+' — '+str(level)
  if typ==48 and 768<=param<=1027:
   seat='راننده' if param<1024 else 'سرنشین';level=param%256;label=('خاموش کردن تهویه '+seat) if level==0 else 'تهویه صندلی '+seat+' — '+str(level)
  if typ==57:label='گرم‌کن شیشه '+('روشن' if param else 'خاموش')
  if typ==72:label='عکس '+('بیرون' if param==2 else 'داخل')
  if typ==1 and param==240:label='خاموش کردن برای به‌روزرسانی'
  if typ==1 and param==1:label='یافتن خودرو و درخواست عکس'
  if typ==55:label='خاموش و قفل کردن'
  if typ==56:label='ورود بدون کلید'
  if typ==80:label='تنظیم تهویه'
  if typ==81:label='برنامه سفر'+(' — شروع' if param else ' — تنظیم')
  if typ==255:continue
  if not label:label=special.get(typ,'کنترل خودرو')+' — '+str(param)
  commands.append(dict(id='%d:%d'%(typ,param),label=label,steps=steps,unsupported=reason,parameters=any(plans.get(n,{}).get('dynamic') for n in names) or any(x.get('name_optional') for x in steps) or (typ in (33,52) and param!=0)))
 result.append(dict(name=profile,hashes={p.name:hashlib.sha256(p.read_bytes()).hexdigest() for p in [cmd,atoms,dbc]},atoms=plans,commands=commands))
# X vehicle feedback verified live: OFF1 -> remote ON2, remoteMode2, HV1.
# Its legacy XML expects ON3 and a nonexistent HV_Network_active signal.
# Reuse the C OEM guards only for private climate recipes, preserving all
# original X/body atoms and requiring byte-identical X/C request frames.
import copy
x=next(p for p in result if p['name']=='Original-X')
c=next(p for p in result if p['name']=='VT-C')
for name in ('power_on','power_off','cool_start','heat_start'):
 assert x['atoms'][name]['frames']==c['atoms'][name]['frames'],name
 atom=copy.deepcopy(x['atoms'][name])
 for phase in ('pre','execute','result'):atom[phase]=copy.deepcopy(c['atoms'][name][phase])
 x['atoms']['x_climate_'+name]=atom
# X remote HVAC produces power=2/remoteMode=2 (verified live), although
# legacy body preconditions expect power 1/3. Reuse exactly C's remote-power
# acceptance branch, not additional gear/READY requirements of our own.
for name in ('door_unlock','door_lock','hazard_on','search_start_horn','search_start_lamp'):
 assert x['atoms'][name]['frames']==c['atoms'][name]['frames'],name
 assert x['atoms'][name]['auth']==c['atoms'][name]['auth'],name
 branch=next(b for b in c['atoms'][name]['pre'] if b['value']=='pass' and
             any(i['signal']=='bcm_remoteMode' and i['relation']=='equal' and i['value']=='2' for i in b['items']))
 x['atoms'][name]['pre'].insert(0,copy.deepcopy(branch))
# Official C omits front ventilation levels 1/3 present in Voyah Tweaks.
# Reuse only those audited atoms after matching the complete CAN schema and
# each seat's existing level-2/off contracts; never extend unknown firmware.
official=next(p for p in result if p['name']=='Official-C-2.2.2')
assert official['hashes']['can-in.xml']==c['hashes']['can-in.xml']
for seat,off in [('Dr','close'),('Pass','close4')]:
 for suffix in ('lv2',off):
  name=seat+'SeatVent_'+suffix
  assert official['atoms'][name]==c['atoms'][name],name
 for level in (1,3):
  name=seat+'SeatVent_lv'+str(level)
  assert name not in official['atoms'],name
  official['atoms'][name]=copy.deepcopy(c['atoms'][name])
out.write_text(json.dumps(result,ensure_ascii=False,separators=(',',':'))+'\n')
