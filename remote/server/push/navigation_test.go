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
