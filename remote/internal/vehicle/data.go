//go:generate python3 ../../TBox/TBox-remote/native/package-native-data.py

package vehicle

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"sync"
)

var compiledData string
var dataOnce sync.Once
var dataErr error
var xSignals map[string][]any
var xPublic map[string][]any
var xMarkers map[string][]string
var xBounds map[string][]float64

func loadData() error {
	dataOnce.Do(func() {
		b, e := base64.StdEncoding.DecodeString(compiledData)
		if e != nil {
			dataErr = e
			return
		}
		z, e := gzip.NewReader(bytes.NewReader(b))
		if e != nil {
			dataErr = e
			return
		}
		defer z.Close()
		b, e = io.ReadAll(io.LimitReader(z, 4<<20))
		if e != nil {
			dataErr = e
			return
		}
		var d struct {
			Plans   json.RawMessage      `json:"plans"`
			Signals map[string][]any     `json:"signals"`
			Public  map[string][]any     `json:"public"`
			Markers map[string][]string  `json:"markers"`
			Bounds  map[string][]float64 `json:"bounds"`
		}
		if dataErr = json.Unmarshal(b, &d); dataErr != nil {
			return
		}
		plansJSON = string(d.Plans)
		xSignals = d.Signals
		xPublic = d.Public
		xMarkers = d.Markers
		xBounds = d.Bounds
	})
	return dataErr
}
