package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHome(t *testing.T) {
	h := &Handler{Monitor: Monitor{Version: "1.2.3-dev<test>"}}
	for method, status := range map[string]int{"GET": 200, "HEAD": 200, "POST": 405} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, "/", nil))
		if w.Code != status {
			t.Errorf("%s: %d", method, w.Code)
		}
		if method == "HEAD" && w.Body.Len() != 0 {
			t.Error("HEAD returned a body")
		}
		if method == "GET" {
			for _, value := range []string{"Bandar", "Online", "APT", "Alpine apk", "Docker/OCI", "npm", "Composer 2", "1.2.3-dev&lt;test&gt;"} {
				if !strings.Contains(w.Body.String(), value) {
					t.Errorf("missing %q", value)
				}
			}
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
				t.Error(w.Header())
			}
		}
	}
}
