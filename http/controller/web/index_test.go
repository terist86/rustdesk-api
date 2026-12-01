package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestIndexRedirectsOnlyToABundledAdminUI(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	for _, tc := range []struct {
		name     string
		bundled  bool
		remote   string
		xff      string
		redirect bool
	}{
		{"bundled UI", true, "203.0.113.7:1", "", true},
		{"API-only behind a trusted proxy", false, "172.18.0.4:1", "198.51.100.9", false},
		{"standalone API-only", false, "203.0.113.7:1", "", false},
		{"standalone, spoofed XFF from public peer", false, "203.0.113.7:1", "198.51.100.9", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := gin.New()
			if err := g.SetTrustedProxies([]string{"172.16.0.0/12"}); err != nil {
				t.Fatal(err)
			}
			g.GET("/", (&Index{AdminBundled: tc.bundled}).Index)
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remote
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			w := httptest.NewRecorder()
			g.ServeHTTP(w, req)
			if got := w.Code == http.StatusFound; got != tc.redirect {
				t.Fatalf("HTTP %d, want redirect=%v", w.Code, tc.redirect)
			}
		})
	}
}
