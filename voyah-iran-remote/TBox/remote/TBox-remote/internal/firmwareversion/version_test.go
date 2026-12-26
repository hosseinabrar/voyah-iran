package firmwareversion

import (
	"bytes"
	"encoding/xml"
	"testing"
)

func TestMaskAndOriginalPriority(t *testing.T) {
	for _, f := range []struct{ o, v string }{{"H97X3630812AF", "2.0.7"}, {"H97C3630812BP", "2.2.2"}} {
		raw := []byte(`<?xml version="1.0"?><versions><!-- keep --><Item name="OEM_Software_Version" value="` + f.o + `" did="F189"/><Item name="TBOX_Software_Version" value="` + f.v + `" did="F195"/><Item name="PartNumber" value="untouched" did="F187"/></versions>`)
		masked, e := Mask(raw)
		if e != nil {
			t.Fatal(e)
		}
		v, e := Version(masked)
		if e != nil || v != f.v {
			t.Fatalf("actual %s %v", v, e)
		}
		o, e := Value(masked, OEM)
		if e != nil || o != f.o {
			t.Fatal(o, e)
		}
		part, e := Value(masked, Part)
		if e != nil || part != "untouched" {
			t.Fatal("original part lost", part, e)
		}
		twice, e := Mask(masked)
		if e != nil || !bytes.Equal(masked, twice) {
			t.Fatal("not idempotent", e)
		}
		var doc struct {
			Items []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:"value,attr"`
				DID   string `xml:"did,attr"`
			} `xml:"Item"`
		}
		if xml.Unmarshal(masked, &doc) != nil {
			t.Fatal("xml")
		}
		if len(doc.Items) != 6 {
			t.Fatal("item loss/duplication")
		}
		for _, i := range doc.Items {
			switch i.Name {
			case OEM:
				if i.Value != "H97X3630812AF" || i.DID != "F189" {
					t.Fatal(i)
				}
			case TBox:
				if i.Value != "2.0.7" || i.DID != "F195" {
					t.Fatal(i)
				}
			case OEM + "_orig", TBox + "_orig", Part + "_orig":
				if i.DID != "" {
					t.Fatal("duplicate DID")
				}
			case "PartNumber":
				if i.Value != XPart || i.DID != "F187" {
					t.Fatal(i)
				}
			}
		}
	}
}
func TestInvalidOriginalDoesNotFallBack(t *testing.T) {
	for _, extra := range []string{`<Item name="TBOX_Software_Version_orig" value=""/>`, `<Item name="TBOX_Software_Version_orig" value="9.9.9"/>`, `<Item name="TBOX_Software_Version_orig" value="2.2.2"/><Item name="TBOX_Software_Version_orig" value="2.0.7"/>`} {
		if _, e := Version([]byte(`<versions><Item name="TBOX_Software_Version" value="2.0.7"/>` + extra + `</versions>`)); e == nil {
			t.Fatal("invalid original accepted")
		}
	}
}

func TestFamilyCompatibility(t *testing.T) {
	for _, tc := range []struct{ oem, version, want string }{
		{"H97X3630812AF", "2.0.7", "H97X"}, {"H97C3630812BP", "2.2.2", "H97C"},
		{"H97C", "2.0.7", ""}, {"H97X", "2.2.2", ""}, {"H97A", "2.0.7", ""}, {"", "2.2.2", ""},
	} {
		raw := []byte(`<versions><Item name="OEM_Software_Version" value="H97X"/><Item name="OEM_Software_Version_orig" value="` + tc.oem + `"/><Item name="TBOX_Software_Version_orig" value="` + tc.version + `"/></versions>`)
		got, _, err := Profile(raw)
		if got != tc.want || (err == nil) != (tc.want != "") {
			t.Errorf("%+v got %q %v", tc, got, err)
		}
	}
}
