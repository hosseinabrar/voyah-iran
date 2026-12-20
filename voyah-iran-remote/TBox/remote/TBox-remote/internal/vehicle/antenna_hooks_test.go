package vehicle

import (
	"strings"
	"testing"
)

func TestAntennaLegacyRuntimeMigration(t *testing.T) {
	old := "# VI Remote SMS lifecycle\n/data/vi-remote/bin/python-runtime /data/vi-remote/bin/sms-runtime.py --restore\n/data/vi-remote/bin/python-runtime /data/vi-remote/bin/sms-runtime.py\nCUSTOM_APN=keep\n"
	got := migrateAntennaRuntime(old)
	if strings.Contains(got, "python-runtime") || strings.Count(got, "/data/vi-remote/bin/r5 r03") != 2 || !strings.Contains(got, "r03 --restore") || !strings.Contains(got, "CUSTOM_APN=keep") {
		t.Fatal(got)
	}
	if migrateAntennaRuntime(got) != got {
		t.Fatal("not idempotent")
	}
}
