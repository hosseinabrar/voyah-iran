"""Create version-specific replacement files OFFLINE from audited source images."""
import os
from pathlib import Path
import hashlib
import json
import tempfile
from radio_signal_patch import patch as patch_radio_signal
from sms_patch import patch

BOX = Path(__file__).resolve().parents[1]
WORK = Path(os.environ.get('VI_TBOX_INPUT_ROOT', BOX/'build-inputs/sources'))
SOURCES = {
    '2.0.7': (WORK/'tbox-enablement-20261108/radio-audit/binaries/hrild', 'hrild',
              '25b8787e5bfe471abb4329c4128e942dab89544ffab4b7aca3e8901b105ed721'),
    '2.2.2': (WORK/'tbox-install-inputs/c-2.2.2/rild', 'rild',
              '70a7ba5f45fe638e59aed836c765975151b976dcd97f116c130c69e2bf5371c5'),
}

def build():
    profiles = {}
    for version, (source, target, expected) in SOURCES.items():
        data = source.read_bytes()
        if hashlib.sha256(data).hexdigest() != expected:
            raise ValueError('Unexpected OFFLINE source: ' + version)
        result = patch(data)
        if version == "2.2.2":
            with tempfile.TemporaryDirectory(prefix="radio-signal-") as work:
                result = patch_radio_signal(result, work)
        name = 'sms-' + version + '.bin'
        (BOX/'telemetry-payload'/name).write_bytes(result)
        profiles[version] = {'file': name, 'target': target,
                             'sha256': hashlib.sha256(result).hexdigest()}
    (BOX/'telemetry-payload/sms-prebuilt.json').write_text(json.dumps(profiles, indent=2)+'\n')

if __name__ == '__main__': build()
