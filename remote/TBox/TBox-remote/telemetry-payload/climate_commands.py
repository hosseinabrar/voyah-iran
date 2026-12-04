"""Independent climate controls for hash-verified VT-C, using its OEM atoms.
900 namespace is private to VI Remote. No client-supplied atoms or CAN frames.
"""
def command(profile, ident, params):
 if not ident.startswith('900:'):return None
 if profile['name']=='Original-X':return x_command(profile,ident,params)
 if profile['name'] not in ('VT-C','Official-C-2.2.2'):return None
 try:code=int(ident.split(':')[1])
 except (ValueError,IndexError):return None
 names=None
 if code==0:names=['ac_stop_nocheck','ac_stop_result']
 elif code==1:
  if 'temperature' not in params:return None
  names=['powerstate_check', 'heat_stop' if params['temperature']<=24 else 'cool_stop', 'power_on', 'cool_start' if params['temperature']<=24 else 'heat_start']
 elif code==5:names=['cool_stop']
 elif code==6:names=['power_on','cool_start']
 elif code==2:
  if set(params)!=set(['temperature']):return None
  names=['ac_ctrl']
 elif code in (3,4):
  names=['powerstate_check','cool_stop','power_on','ac_start_appointment','ac_start_check','empty_800ms','windshield_open_nocheck','windshield_open_result'] if code==4 else ['windshield_close_nocheck','windshield_close_result']
 elif code in (8,9):
  names=['DrSeatHeat_close','DrSeatVent_close','PassSeatHeat_close','PassSeatVent_close4']
  if code==9:names+=['windshield_close_nocheck','windshield_close_result','cool_stop','heat_stop','ac_stop_nocheck','ac_stop_result']
 else:
  group,level=divmod(code,10)
  if group not in (1,2,3,4) or level>3:return None
  seat='Dr' if group in (1,2) else 'Pass'
  feature='Heat' if group in (1,3) else 'Vent'
  # Independent off must not invoke OEM bundle power_off.
  names=[]
  if level:
   names=(['win_close_check'] if feature=='Heat' else [])+['power_on',seat+'Seat'+('Vent' if feature=='Heat' else 'Heat')+('_close4' if seat=='Pass' and feature=='Heat' else '_close')]
  names.append(seat+'Seat'+feature+('_lv'+str(level) if level else '_close4' if seat=='Pass' and feature=='Vent' else '_close'))
 if code in (1,4):
  if set(params)-set(['defrost','temperature','driverHeat','driverVent','passengerHeat','passengerVent']):return None
  if params.get('defrost',0) not in (0,1):return None
  if code==1 and 'defrost' in params:
   names+=['windshield_open_nocheck','windshield_open_result'] if params['defrost']==1 else ['windshield_close_nocheck','windshield_close_result']
  for seat,owner in [('Dr','driver'),('Pass','passenger')]:
   heat=params.get(owner+'Heat',0);vent=params.get(owner+'Vent',0)
   if heat and vent:return None
   for feature,level in [('Heat',heat),('Vent',vent)]:
    if not isinstance(level,(int,float)) or level not in (0,1,2,3):return None
    if owner+feature not in params:continue
    if level and feature=='Heat':names.append('win_close_check')
    names.append(seat+'Seat'+feature+('_lv'+str(int(level)) if level else '_close4' if seat=='Pass' and feature=='Vent' else '_close'))
 elif code!=2 and params:return None
 if code==1:
  # Applying glass/seat settings can clear one-touch mode on C.
  # Finish with the requested mode, after rechecking OEM remote power.
  start='cool_start' if params['temperature']<=24 else 'heat_start'
  names.remove(start)
  names+=['power_on',start]
 if any(n not in profile['atoms'] or profile['atoms'][n]['unsupported'] for n in names):return None
 steps=[dict(name=n,only_if_hvac_off=True) if code==4 and n in ('cool_stop','ac_start_appointment','ac_start_check') else {'name':n} for n in names]
 # OEM start/stop atoms only accept a transition. Preserve their guards, but
 # skip an unnecessary transition when its fresh signal is already at target.
 for step in steps:
  n=step['name']
  if n in ('cool_stop','heat_stop','cool_start','heat_start'):
   step['only_if_signal']='AC_OneTouch'+('Cool' if 'cool' in n else 'Heat')+'Sts'
   step['only_if_value']=0 if n.endswith('start') else 1
 return {'climate_parameters':True,'id':ident,'unsupported':'','steps':steps}


def activation_atom(name, params):
 """Shared by all native recipes, including legacy and scheduled commands."""
 if name=='ac_ctrl':
  return any(params.get(k,0)>0 for k in ('power','cool','heat','glass','driverHeat','driverVent','passengerHeat','passengerVent'))
 return (name in ('x_climate_cool_start','x_climate_heat_start','ac_start','ac_start_appointment','cool_start','cool_start2','heat_start','heat_start2','windshield_open_nocheck') or ('Seat' in name and '_lv' in name))

def battery_status(soc):
 if isinstance(soc,bool) or not isinstance(soc,(int,float)) or not 0<=soc<=100:return 'data_unavailable'
 return 'battery_low' if soc<20 else ''


def x_command(profile, ident, params):
 """X one-touch and independent front heat; never substitute C's 0x91."""
 try:code=int(ident.split(':')[1])
 except (ValueError,IndexError):return None
 if code in (0,8,9):
  if params:return None
  names=['DrSeatHeat_close','PassSeatHeat_close']
  if code==0:names=['cool_stop','heat_stop']
  elif code==9:names=['cool_stop','heat_stop']+names
  return dict(id=ident,unsupported='',climate_parameters=True,steps=x_steps(names))
 if code==1:
  if set(params)!=set(['heat','driverHeat','driverVent','passengerHeat','passengerVent']):return None
  if params['heat'] not in (0,1) or params['driverVent'] or params['passengerVent']:return None
  if any(params[k] not in (0,1,2,3) for k in ('driverHeat','passengerHeat')):return None
  mode='heat' if params['heat'] else 'cool'
  names=['x_climate_power_on','cool_stop' if params['heat'] else 'heat_stop','x_climate_'+mode+'_start']
  for seat,k in [('Dr','driverHeat'),('Pass','passengerHeat')]:
   level=int(params[k]);names.append(seat+'SeatHeat_'+('lv'+str(level) if level else 'close'))
  if any(n not in profile['atoms'] or profile['atoms'][n]['unsupported'] for n in names):return None
  return dict(id=ident,unsupported='',climate_parameters=True,steps=x_steps(names),require_zero=['dscu_fsvh_drSeatVentSts','dscu_fsvh_passSeatVentSts'])
 if params:return None
 if code in (50,51):
  names=['x_climate_power_on','heat_stop' if code==50 else 'cool_stop','x_climate_cool_start' if code==50 else 'x_climate_heat_start']
  guards=[]
 elif code in (52,53):
  names=['cool_stop' if code==52 else 'heat_stop'];guards=[]
 elif code in (10,11,12,13,30,31,32,33):
  seat='Dr' if code<20 else 'Pass';level=code%10
  names=(['x_climate_power_on'] if level else [])+[seat+'SeatHeat_'+('lv'+str(level) if level else 'close')]
  # No proven X ventilation transport: never claim the opposite mode was stopped.
  guards=['dscu_fsvh_'+('dr' if seat=='Dr' else 'pass')+'SeatVentSts'] if level else []
 else:return None
 if any(n not in profile['atoms'] or profile['atoms'][n]['unsupported'] for n in names):return None
 steps=x_steps(names)
 return dict(id=ident,unsupported='',climate_parameters=True,require_zero=guards,steps=steps)

def battery_percent(profile_name, raw):
 if isinstance(raw,bool) or not isinstance(raw,(int,float)):return None
 return raw * .1 if profile_name=='Original-X' else raw

def x_steps(names):
 steps=[{'name':n} for n in names]
 for step in steps:
  name=step['name']
  if name in ('cool_stop','heat_stop','x_climate_cool_start','x_climate_heat_start'):
   step['only_if_signal']='AC_OneTouch'+('Cool' if 'cool' in name else 'Heat')+'Sts'
   step['only_if_value']=0 if name.endswith('start') else 1
 return steps
