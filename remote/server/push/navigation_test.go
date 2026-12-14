package main

import (
	"net/url"
	"testing"
)

func TestMapLinks(t *testing.T) {
	for _, s := range []string{"http://neshan.org/a", "https://nshn.ir:8080/a", "https://nshn.ir@localhost/", "https://nshn.ir.fake/", "https://www.google.com/url"} {
		u, _ := url.Parse(s)
		if mapURL(u) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{`data-ssr-loc="51.34,35.71"`, `"longitude":51.34,"latitude":35.71`, `!3d35.71!4d51.34`} {
		if mapPoint(s) != "35.71,51.34" {
			t.Fatal(s)
		}
	}
}

func TestSearchEndpoint(t *testing.T) {
	raw, err := searchURL("میدان آزادی", 35.699, 51.338)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host != "api.neshan.org" || u.Path != "/v3/search" || u.Query().Get("q") != `{"center":{"latitude":35.699,"longitude":51.338},"term":"میدان آزادی"}` {
		t.Fatal(raw)
	}
}
