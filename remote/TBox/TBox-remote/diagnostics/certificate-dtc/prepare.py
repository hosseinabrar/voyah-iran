#!/usr/bin/env python3
"""Offline-only: prepare an exact, single-DTC config replacement for review.
Never edits a device or changes a binary. Inputs are retained next to outputs.
"""
import argparse, hashlib, json, re
from pathlib import Path
import xml.etree.ElementTree as ET

def prepare(raw):
 root=ET.fromstring(raw)
 matches=[e for e in root.findall('Item') if e.get('name')=='Digital_Certificate_Usage_Failure' and e.get('code') in ('B244342','A44342') and e.get('index')=='26']
 if len(matches)!=1 or matches[0].get('enable')!='true':
  raise ValueError('Expected exactly one enabled certificate DTC, index 26')
 pattern=rb'<Item\b[^>]*>'
 targets=[]
 for m in re.finditer(pattern,raw):
  element=ET.fromstring(m.group() if m.group().endswith(b'/>') else m.group()[:-1]+b'/>')
  if element.attrib==matches[0].attrib:targets.append(m)
 if len(targets)!=1:raise ValueError('Ambiguous certificate entry')
 m=targets[0];replacement,count=re.subn(rb'\benable="true"',b'enable="false"',m.group())
 if count!=1:raise ValueError('Unexpected enable encoding')
 result=raw[:m.start()]+replacement+raw[m.end():]
 # Confirm exact semantic scope as well as a one-attribute byte replacement.
 before=ET.fromstring(raw);after=ET.fromstring(result)
 for e in after.findall('Item'):
  if e.get('name')=='Digital_Certificate_Usage_Failure' and e.get('index')=='26':e.set('enable','true')
 if ET.tostring(before)!=ET.tostring(after):raise ValueError('Unrelated config changed')
 return result

def main():
 ap=argparse.ArgumentParser();ap.add_argument('source',type=Path);ap.add_argument('output',type=Path);a=ap.parse_args()
 raw=a.source.read_bytes();result=prepare(raw);a.output.mkdir(parents=True,exist_ok=True)
 (a.output/'tbox_dtc.xml.original').write_bytes(raw)
 (a.output/'tbox_dtc.xml').write_bytes(result)
 (a.output/'manifest.json').write_text(json.dumps({'source_sha256':hashlib.sha256(raw).hexdigest(),'replacement_sha256':hashlib.sha256(result).hexdigest(),'dtc':'B244342','index':26,'change':'enable=false','other_entries':'unchanged'},indent=2)+'\n')
 print('Prepared single-DTC replacement; not installed')
if __name__=='__main__':main()
