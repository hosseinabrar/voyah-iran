// Package firmwareversion separates stored OEM identity from presentation.
package firmwareversion

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

const OEM = "OEM_Software_Version"
const TBox = "TBOX_Software_Version"
const Part = "PartNumber"
const XPart = "H97X3630810AF"

var Err = errors.New("invalid firmware version metadata")

type Item struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

func Value(raw []byte, key string) (string, error) {
	var doc struct {
		XMLName xml.Name `xml:"versions"`
		Items   []Item   `xml:"Item"`
	}
	if xml.Unmarshal(raw, &doc) != nil {
		return "", Err
	}
	values := map[string]string{}
	for _, i := range doc.Items {
		if i.Name == key || i.Name == key+"_orig" {
			if _, ok := values[i.Name]; ok {
				return "", Err
			}
			values[i.Name] = i.Value
		}
	}
	if v, ok := values[key+"_orig"]; ok {
		if v == "" {
			return "", Err
		}
		return v, nil
	}
	if v := values[key]; v != "" {
		return v, nil
	}
	return "", Err
}
func Version(raw []byte) (string, error) {
	v, e := Value(raw, TBox)
	if e != nil || (v != "2.0.7" && v != "2.2.2") {
		return "", Err
	}
	return v, nil
}

// Mask keeps all unrelated XML tokens/attributes. Original entries intentionally
// have no DID: duplicating F187/F189/F195 would make OEM diagnostic lookup ambiguous.
func Mask(raw []byte) ([]byte, error) {
	version, e := Version(raw)
	if e != nil {
		return nil, e
	}
	oem, e := Value(raw, OEM)
	if e != nil {
		return nil, e
	}
	part, e := Value(raw, Part)
	if e != nil {
		return nil, e
	}
	expected := map[string]string{"2.0.7": "H97X3630812AF", "2.2.2": "H97C3630812BP"}
	saved := map[string]string{OEM: oem, TBox: version, Part: part}
	display := map[string]string{OEM: expected["2.0.7"], TBox: "2.0.7", Part: XPart}
	d := xml.NewDecoder(bytes.NewReader(raw))
	var out bytes.Buffer
	enc := xml.NewEncoder(&out)
	seen := map[string]bool{}
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch token := t.(type) {
		case xml.StartElement:
			if token.Name.Local == "Item" {
				name := ""
				for _, a := range token.Attr {
					if a.Name.Local == "name" {
						name = a.Value
					}
				}
				if _, ok := saved[name]; ok {
					seen[name] = true
					for j, a := range token.Attr {
						if a.Name.Local == "value" {
							token.Attr[j].Value = display[name]
						}
					}
				}
				if name == OEM+"_orig" || name == TBox+"_orig" || name == Part+"_orig" {
					seen[name] = true
				}
				t = token
			}
		case xml.EndElement:
			if token.Name.Local == "versions" {
				for _, key := range []string{OEM, TBox, Part} {
					if !seen[key] {
						return nil, Err
					}
					if !seen[key+"_orig"] {
						entry := Item{key + "_orig", saved[key]}
						if err := enc.EncodeElement(entry, xml.StartElement{Name: xml.Name{Local: "Item"}}); err != nil {
							return nil, err
						}
					}
				}
			}
		}
		if err := enc.EncodeToken(t); err != nil {
			return nil, err
		}
	}
	if e := enc.Flush(); e != nil {
		return nil, e
	}
	return out.Bytes(), nil
}

// Profile selects the original OEM family, then validates binary compatibility.
func Profile(raw []byte) (family, version string, err error) {
	oem, e := Value(raw, OEM)
	if e != nil {
		return "", "", Err
	}
	v, e := Version(raw)
	if e != nil {
		return "", "", Err
	}
	switch {
	case strings.HasPrefix(oem, "H97X") && v == "2.0.7":
		return "H97X", v, nil
	case strings.HasPrefix(oem, "H97C") && v == "2.2.2":
		return "H97C", v, nil
	}
	return "", "", Err
}
