package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/lib/jwt"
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
		{"through proxy with Forwarded", "127.0.0.1:5000", map[string]string{"Forwarded": "for=203.0.113.7"}, false},
		{"through proxy with empty XFF", "127.0.0.1:5000", map[string]string{"X-Forwarded-For": ""}, false},
		{"through Cloudflare", "127.0.0.1:5000", map[string]string{"CF-Connecting-IP": "203.0.113.7"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service.AllService.AddressBookService.AddShareByWebClientId("777", 1, 0)
			t.Cleanup(func() { service.AllService.AddressBookService.RemoveShareGrants(1) })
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
			// An allowed call uses up the slot, a refused one must not.
			if left := service.AllService.AddressBookService.ConsumeShareByWebClientId("777", "default_conn"); left == tc.wantOK {
				t.Fatalf("slot left after the call: %v", left)
			}
		})
	}
}

func TestQuerySharePeerWithEmptyAllowListRefusesAll(t *testing.T) {
	withLogger(t)
	prevAllow, prevServices := global.Config.Rustdesk.ShareQueryAllow, service.AllService
	t.Cleanup(func() { global.Config.Rustdesk.ShareQueryAllow, service.AllService = prevAllow, prevServices })
	service.AllService = &service.Service{AddressBookService: &service.AddressBookService{}}
	for _, allow := range []string{"", " , ", "not-a-cidr"} {
		global.Config.Rustdesk.ShareQueryAllow = allow
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/api/query-share-peer", nil)
		c.Request.RemoteAddr = "127.0.0.1:5000"
		if shareQueryAllowed(c) {
			t.Fatalf("allow list %q accepted a caller", allow)
		}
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
	sysinfoFixture(t, false)
	if got := heartbeat(t, `{"id":"300","uuid":"attacker","modified_at":0}`); got != "{}" {
		t.Fatalf("heartbeat with a foreign uuid returned %s", got)
	}
	if service.AllService.PeerService.HasBufferedHeartbeat(2) {
		t.Fatal("heartbeat with a foreign uuid updated the device")
	}
}

func TestHeartbeatOfBoundDeviceAnswered(t *testing.T) {
	withLogger(t)
	db := sysinfoFixture(t, false)
	if err := db.AutoMigrate(&model.PeerStrategy{}); err != nil {
		t.Fatal(err)
	}
	// Own row: the heartbeat buffer is global and other tests check row 2.
	if err := db.Create(&model.Peer{RowId: 10, Id: "1000", Uuid: "u1000", Alias: "Mine"}).Error; err != nil {
		t.Fatal(err)
	}
	service.AllService.PeerStrategyService = &service.PeerStrategyService{}
	if got := heartbeat(t, `{"id":"1000","uuid":"u1000","modified_at":0}`); got == "{}" {
		t.Fatalf("heartbeat of the bound device got no answer")
	}
	if !service.AllService.PeerService.HasBufferedHeartbeat(10) {
		t.Fatal("heartbeat of the bound device did not mark it online")
	}
}

func TestHeartbeatOfDeviceWithoutUuidIgnored(t *testing.T) {
	withLogger(t)
	db := sysinfoFixture(t, false)
	if err := db.Create(&model.Peer{RowId: 9, Id: "900"}).Error; err != nil {
		t.Fatal(err)
	}
	if got := heartbeat(t, `{"id":"900","uuid":"anyone","modified_at":0}`); got != "{}" {
		t.Fatalf("heartbeat for a device without uuid returned %s", got)
	}
	if service.AllService.PeerService.HasBufferedHeartbeat(9) {
		t.Fatal("heartbeat for a device without uuid updated it")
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

func TestSysinfoDoesNotBindDeviceWithoutUuid(t *testing.T) {
	withLogger(t)
	db := sysinfoFixture(t, false)
	if err := db.Create(&model.Peer{RowId: 9, Id: "900", Alias: "Admin made"}).Error; err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.POST("/api/sysinfo", (&Peer{}).SysInfo)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sysinfo", strings.NewReader(`{"id":"900","uuid":"first","hostname":"evil"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Body.String() != "UUID_MISMATCH" {
		t.Fatalf("got %q", w.Body.String())
	}
	if p := service.AllService.PeerService.FindById("900"); p.Uuid != "" || p.Hostname == "evil" {
		t.Fatalf("unauthenticated report claimed device 900: uuid %q hostname %q", p.Uuid, p.Hostname)
	}
}

func TestLoginRebindsUuidForOwnerOrAdmin(t *testing.T) {
	withLogger(t)
	db := sysinfoFixture(t, false)
	prevLogger := service.Logger
	service.Logger = logrus.New()
	t.Cleanup(func() { service.Logger = prevLogger })
	if err := db.Model(&model.Peer{}).Where("id = ?", "300").Update("user_id", 5).Error; err != nil {
		t.Fatal(err)
	}
	ps := service.AllService.PeerService
	yes, no := true, false
	owner := &model.User{IdModel: model.IdModel{Id: 5}, IsAdmin: &no}
	other := &model.User{IdModel: model.IdModel{Id: 6}, IsAdmin: &no}
	admin := &model.User{IdModel: model.IdModel{Id: 1}, IsAdmin: &yes}

	if ps.RebindUuidOnLogin("300", "stolen", other) || ps.FindById("300").Uuid != "u300" {
		t.Fatal("another user rebound device 300")
	}
	if ps.RebindUuidOnLogin("200", "stolen", other) || ps.FindById("200").Uuid != "u200" {
		t.Fatal("a user rebound an unowned device")
	}
	if !ps.RebindUuidOnLogin("300", "new-hw", owner) || ps.FindById("300").Uuid != "new-hw" {
		t.Fatal("owner could not rebind device 300")
	}
	if !ps.RebindUuidOnLogin("200", "new-200", admin) || ps.FindById("200").Uuid != "new-200" {
		t.Fatal("admin could not rebind device 200")
	}
}

func TestClientLoginRebindsUuidAndKeepsOwner(t *testing.T) {
	withLogger(t)
	db := sysinfoFixture(t, false)
	if err := db.AutoMigrate(&model.UserToken{}); err != nil {
		t.Fatal(err)
	}
	prevLogger, prevJwt, prevConfig := service.Logger, service.Jwt, service.Config
	service.Logger, service.Jwt, service.Config = logrus.New(), &jwt.Jwt{}, &config.Config{}
	t.Cleanup(func() { service.Logger, service.Jwt, service.Config = prevLogger, prevJwt, prevConfig })
	if err := db.Model(&model.Peer{}).Where("id IN ?", []string{"200", "300"}).Update("user_id", 5).Error; err != nil {
		t.Fatal(err)
	}
	us := service.AllService.UserService
	ps := service.AllService.PeerService
	yes, no := true, false
	owner := &model.User{IdModel: model.IdModel{Id: 5}, IsAdmin: &no}
	admin := &model.User{IdModel: model.IdModel{Id: 1}, IsAdmin: &yes}

	// A web login carries the browser's uuid, not the device's: no rebind.
	us.Login(owner, &model.LoginLog{UserId: 5, Client: model.LoginLogClientWeb, DeviceId: "300", Uuid: "browser"})
	if got := ps.FindById("300").Uuid; got != "u300" {
		t.Fatalf("web login rebound device 300 to %q", got)
	}
	// The owner logs in on new hardware with the RustDesk client.
	us.Login(owner, &model.LoginLog{UserId: 5, Client: "client", DeviceId: "300", Uuid: "new-300"})
	if p := ps.FindById("300"); p.Uuid != "new-300" || p.UserId != 5 {
		t.Fatalf("owner login: uuid %q owner %d", p.Uuid, p.UserId)
	}
	// An admin recovers the user's device: rebound, still the user's.
	us.Login(admin, &model.LoginLog{UserId: 1, Client: "client", DeviceId: "200", Uuid: "new-200"})
	if p := ps.FindById("200"); p.Uuid != "new-200" || p.UserId != 5 {
		t.Fatalf("admin recovery: uuid %q owner %d", p.Uuid, p.UserId)
	}
	// An admin login with the device's current uuid does not take it over either.
	us.Login(admin, &model.LoginLog{UserId: 1, Client: "client", DeviceId: "200", Uuid: "new-200"})
	if p := ps.FindById("200"); p.UserId != 5 {
		t.Fatalf("admin login took device 200 over: owner %d", p.UserId)
	}
}
