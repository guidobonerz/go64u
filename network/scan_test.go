package network

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, routes map[string]string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

func TestProbeAddr(t *testing.T) {
	ultimate := serve(t, map[string]string{
		"/v1/version": `{"version":"0.1","errors":[]}`,
		"/v1/info":    `{"product":"Ultimate 64 Elite","firmware_version":"3.12","hostname":"u64-sx","unique_id":"ABC123","errors":[]}`,
	})
	found, ok := probeAddr(ultimate)
	if !ok || found.Product != "Ultimate 64 Elite" || found.Hostname != "u64-sx" || found.UniqueID != "ABC123" {
		t.Errorf("Ultimate not recognised: %+v, %v", found, ok)
	}

	// Older firmware: no /v1/info.
	if _, ok := probeAddr(serve(t, map[string]string{"/v1/version": `{"version":"0.1","errors":[]}`})); !ok {
		t.Error("Ultimate without /v1/info not recognised")
	}

	for name, routes := range map[string]map[string]string{
		"other web server":  {"/": "<html></html>"},
		"html for any path": {"/v1/version": "<html>router</html>"},
		"other rest api":    {"/v1/version": `{"version":"2.0"}`},
	} {
		if _, ok := probeAddr(serve(t, routes)); ok {
			t.Errorf("%s taken for an Ultimate", name)
		}
	}
}
