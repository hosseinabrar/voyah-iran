"""Independent climate controls for hash-verified VT-C, using its OEM atoms.
900 namespace is private to VI Remote. No client-supplied atoms or CAN frames.
"""
def command(profile, ident, params):
 if not ident.startswith('900:'):return None
 if profile['name']!='VT-C':return None
 try:code=int(ident.split(':')[1])
 except (ValueError,IndexError):return None
 names=None
 if code==0:names=['ac_stop_nocheck','ac_stop_result']
 elif code==1:
  if 'temperature' not in params:return None
  names=['powerstate_check','power_on', 'heat_stop' if params['temperature']<=24 else 'cool_stop', 'cool_start' if params['temperature']<=24 else 'heat_start','ac_ctrl']
 elif code==5:names=['cool_stop']
 elif code==6:names=['power_on','cool_start']
 elif code==2:
  if set(params)!=set(['temperature']):return None
  names=['ac_ctrl']
 elif code in (3,4):
  names=['powerstate_check','power_on','cool_stop','ac_start_appointment','ac_start_check','empty_800ms','windshield_open_nocheck','windshield_open_result'] if code==4 else ['windshield_close_nocheck','windshield_close_result']
  if code==4 and 'temperature' in params:names.append('ac_ctrl')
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
  if set(params)-set(['temperature','driverHeat','driverVent','passengerHeat','passengerVent']):return None
  for seat,owner in [('Dr','driver'),('Pass','passenger')]:
   heat=params.get(owner+'Heat',0);vent=params.get(owner+'Vent',0)
   if heat and vent:return None
   for feature,level in [('Heat',heat),('Vent',vent)]:
    if not isinstance(level,(int,float)) or level not in (0,1,2,3):return None
    if owner+feature not in params:continue
    if level and feature=='Heat':names.append('win_close_check')
    names.append(seat+'Seat'+feature+('_lv'+str(int(level)) if level else '_close4' if seat=='Pass' and feature=='Vent' else '_close'))
 elif code!=2 and params:return None
 if any(n not in profile['atoms'] or profile['atoms'][n]['unsupported'] for n in names):return None
 return {'climate_parameters':True,'id':ident,'unsupported':'','steps':[dict(name=n,only_if_hvac_off=True) if code==4 and n in ('cool_stop','ac_start_appointment','ac_start_check') else {'name':n} for n in names]}


def activation_atom(name, params):
 """Shared by all native recipes, including legacy and scheduled commands."""
 if name=='ac_ctrl':
  return any(params.get(k,0)>0 for k in ('power','cool','heat','glass','driverHeat','driverVent','passengerHeat','passengerVent'))
 return (name in ('ac_start','ac_start_appointment','cool_start','cool_start2','heat_start','heat_start2','windshield_open_nocheck') or ('Seat' in name and '_lv' in name))

def battery_status(soc):
 if isinstance(soc,bool) or not isinstance(soc,(int,float)) or not 0<=soc<=100:return 'data_unavailable'
 return 'battery_low' if soc<20 else ''
