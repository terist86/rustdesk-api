package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func clientIPFor(t *testing.T, trust, remote, xff string) string {
	t.Helper()
	g := gin.New()
	if err := g.SetTrustedProxies(trustedProxies(trust)); err != nil {
		t.Fatal(err)
	}
	var got string
	g.GET("/", func(c *gin.Context) { got = c.ClientIP() })
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remote
	req.Header.Set("X-Forwarded-For", xff)
	g.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestTrustProxy(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	for _, tc := range []struct {
		name, trust, remote, want string
	}{
		{"default: public client cannot spoof", "", "203.0.113.7:1", "203.0.113.7"},
		{"default: proxy on the docker network", "", "172.18.0.5:1", "198.51.100.9"},
		{"none: proxy header ignored", "none", "172.18.0.5:1", "172.18.0.5"},
		{"explicit list: listed proxy", "10.1.2.3", "10.1.2.3:1", "198.51.100.9"},
		{"explicit list: unlisted private peer", "10.1.2.3", "172.18.0.5:1", "172.18.0.5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := clientIPFor(t, tc.trust, tc.remote, "198.51.100.9"); got != tc.want {
				t.Fatalf("client IP %s, want %s", got, tc.want)
			}
		})
	}
}
