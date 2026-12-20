package release

import (
	"embed"
	"encoding/json"
)

//go:embed version.json
var source embed.FS

type Version struct {
	Code int    `json:"code"`
	Name string `json:"name"`
}

var Current = func() Version {
	var v Version
	b, e := source.ReadFile("version.json")
	if e != nil {
		panic(e)
	}
	if json.Unmarshal(b, &v) != nil || v.Code < 1 || v.Name == "" {
		panic("invalid release version")
	}
	return v
}()
