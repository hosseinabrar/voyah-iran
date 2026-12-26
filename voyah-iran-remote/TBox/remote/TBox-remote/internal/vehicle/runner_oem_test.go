package vehicle

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestOriginalOEMIdentifier(t *testing.T) {
	path := filepath.Join(t.TempDir(), "versions.xml")
	for _, tc := range []struct{ extra, want string }{
		{"", "H97X3630812AF"},
		{`<Item name="OEM_Software_Version_orig" value="H97C3630812BP"/>`, "H97C3630812BP"},
	} {
		raw := `<versions><Item name="OEM_Software_Version" value="H97X3630812AF"/>` + tc.extra + "</versions>"
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		if Run([]string{"r11", path}, nil, &out, &stderr) != 0 || out.String() != tc.want+"\n" {
			t.Fatal(out.String(), stderr.String())
		}
	}
}
