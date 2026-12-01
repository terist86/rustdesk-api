package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/sirupsen/logrus"
)

func withLogger(t *testing.T) {
	t.Helper()
	prev := global.Logger
	global.Logger = logrus.New()
	t.Cleanup(func() { global.Logger = prev })
}

func TestQuerySharePeerOnlyFromAllowedDirectCallers(t *testing.T) {
	withLogger(t)
	prevAllow, prevServices := global.Config.Rustdesk.ShareQueryAllow, service.AllService
	t.Cleanup(func() { global.Config.Rustdesk.ShareQueryAllow, service.AllService = prevAllow, prevServices })
	global.Config.Rustdesk.ShareQueryAllow = config.DefaultShareQueryAllow
	service.AllService = &service.Service{AddressBookService: &service.AddressBookService{}}

	for _, tc := range []struct {
		name, remote string
		headers      map[string]string
		wantOK       bool
	}{
		{"loopback hbbs", "127.0.0.1:5000", nil, true},
		{"docker network hbbs", "172.18.0.3:5000", nil, true},
		{"public client", "203.0.113.7:5000", nil, false},
		{"public client spoofing XFF", "203.0.113.7:5000", map[string]string{"X-Forwarded-For": "127.0.0.1"}, false},
		{"through reverse proxy", "172.18.0.2:5000", map[string]string{"X-Forwarded-For": "203.0.113.7"}, false},
		{"through proxy with X-Real-IP", "127.0.0.1:5000", map[string]string{"X-Real-IP": "203.0.113.7"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service.AllService.AddressBookService.AddShareByWebClientId("777", 0)
			t.Cleanup(func() { service.AllService.AddressBookService.DeleteAllShareByWebClientId("777") })
			r := gin.New()
			r.GET("/api/query-share-peer", (&WebClient{}).QuerySharePeer)
			req := httptest.NewRequest(http.MethodGet, "/api/query-share-peer?peer_id=777&conn_type=default_conn", nil)
			req.RemoteAddr = tc.remote
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			gotOK := strings.Contains(w.Body.String(), `"code":0`)
			if gotOK != tc.wantOK {
				t.Fatalf("got %s, want ok=%v", w.Body.String(), tc.wantOK)
			}
			// A refused call must not use up the slot.
			if !tc.wantOK && !service.AllService.AddressBookService.ConsumeShareByWebClientId("777", "default_conn") {
				t.Fatal("refused call consumed the share slot")
			}
		})
	}
}

func heartbeat(t *testing.T, body string) string {
	t.Helper()
	r := gin.New()
	r.POST("/api/heartbeat", (&Index{}).Heartbeat)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/heartbeat", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w.Body.String()
}

func TestHeartbeatRequiresRegisteredUuid(t *testing.T) {
	withLogger(t)
	db := sysinfoFixture(t, false)
	if got := heartbeat(t, `{"id":"300","uuid":"attacker","modified_at":0}`); got != "{}" {
		t.Fatalf("heartbeat with a foreign uuid returned %s", got)
	}
	var p model.Peer
	db.Where("id = ?", "300").First(&p)
	if p.LastOnlineTime != 0 {
		t.Fatal("heartbeat with a foreign uuid updated the device")
	}
}

func TestSysinfoRejectsForeignUuid(t *testing.T) {
	withLogger(t)
	sysinfoFixture(t, false)
	r := gin.New()
	r.POST("/api/sysinfo", (&Peer{}).SysInfo)
	post := func(body string) string {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/sysinfo", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		return w.Body.String()
	}
	if got := post(`{"id":"300","uuid":"attacker","hostname":"evil","username":"evil"}`); got != "UUID_MISMATCH" {
		t.Fatalf("foreign uuid: got %q", got)
	}
	if p := service.AllService.PeerService.FindById("300"); p.Hostname == "evil" || p.Uuid != "u300" {
		t.Fatalf("foreign uuid changed device 300: hostname %q uuid %q", p.Hostname, p.Uuid)
	}
	if got := post(`{"id":"300","uuid":"u300","hostname":"real"}`); got != "SYSINFO_UPDATED" {
		t.Fatalf("own uuid: got %q", got)
	}
	if p := service.AllService.PeerService.FindById("300"); p.Hostname != "real" {
		t.Fatalf("own uuid did not update hostname: %q", p.Hostname)
	}
}

func TestSysinfoBindsUuidOfDeviceWithoutOne(t *testing.T) {
	withLogger(t)
	db := sysinfoFixture(t, false)
	if err := db.Create(&model.Peer{RowId: 9, Id: "900"}).Error; err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.POST("/api/sysinfo", (&Peer{}).SysInfo)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sysinfo", strings.NewReader(`{"id":"900","uuid":"first"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Body.String() != "SYSINFO_UPDATED" {
		t.Fatalf("got %q", w.Body.String())
	}
	if p := service.AllService.PeerService.FindById("900"); p.Uuid != "first" {
		t.Fatalf("uuid not bound: %q", p.Uuid)
	}
}
