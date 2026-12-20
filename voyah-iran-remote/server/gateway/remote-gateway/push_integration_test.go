package main

import (
	"net/http/httptest"
	"os"
	"testing"
	"voyah/remote/server/gateway/remote-gateway/push"
)

func TestIntegratedPush(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := push.Open(""); err == nil {
		t.Fatal("missing keys accepted")
	}
	if err := os.WriteFile("keys.json", []byte(`{"Public":"existing","Private":"fixture"}`), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := push.Open("")
	if err != nil {
		t.Fatal(err)
	}
	mux := (&gateway{notifications: h}).handler()
	for _, tc := range []struct {
		method, path string
		status       int
		body         string
	}{
		{"GET", "/healthz", 200, "ok\n"},
		{"GET", "/v2/push/key", 200, "existing"},
		{"POST", "/v2/push/departure", 401, ""},
		{"POST", "/v2/push/register", 400, ""},
	} {
		r := httptest.NewRecorder()
		mux.ServeHTTP(r, httptest.NewRequest(tc.method, tc.path, nil))
		if r.Code != tc.status || r.Body.String() != tc.body {
			t.Errorf("%s: %d %q", tc.path, r.Code, r.Body.String())
		}
	}
}
