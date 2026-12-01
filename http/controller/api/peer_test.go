package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func sysinfoFixture(t *testing.T, presetEnabled bool) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "sysinfo.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.Peer{}, &model.LoginLog{}, &model.AddressBook{}, &model.AddressBookCollection{}); err != nil {
		t.Fatal(err)
	}
	prevDB, prevServices := service.DB, service.AllService
	prevPreset, prevDeviceBooks := global.Config.App.PresetAddressBook, global.Config.App.DeviceAddressBooks
	t.Cleanup(func() {
		service.DB, service.AllService = prevDB, prevServices
		global.Config.App.PresetAddressBook, global.Config.App.DeviceAddressBooks = prevPreset, prevDeviceBooks
	})
	service.DB = db
	service.AllService = &service.Service{UserService: &service.UserService{}, PeerService: &service.PeerService{}, AddressBookService: &service.AddressBookService{}}
	global.Config.App.PresetAddressBook = presetEnabled
	global.Config.App.DeviceAddressBooks = false

	for _, c := range []model.AddressBookCollection{{IdModel: model.IdModel{Id: 1}, UserId: 1, Name: "Servers"}, {IdModel: model.IdModel{Id: 2}, UserId: 1, Name: "Other"}} {
		if err := db.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []model.Peer{
		{RowId: 1, Id: "200", Uuid: "u200"},                               // known before the option, not enrolled
		{RowId: 2, Id: "300", Uuid: "u300", Alias: "Admin name", AbId: 2}, // enrolled by the admin
	} {
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&model.AddressBook{Id: "300", Alias: "Admin name", UserId: 1, CollectionId: 2}).Error; err != nil {
		t.Fatal(err)
	}
	// Added by the admin with an empty alias: peers has ab_id 0 and no alias,
	// but the device is already in an admin book.
	if err := db.Create(&model.Peer{RowId: 3, Id: "400", Uuid: "u400"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.AddressBook{Id: "400", UserId: 1, CollectionId: 2}).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func postSysinfo(t *testing.T, id string) {
	t.Helper()
	r := gin.New()
	r.POST("/api/sysinfo", (&Peer{}).SysInfo)
	body := `{"id":"` + id + `","uuid":"u` + id + `","hostname":"host` + id + `","os":"windows",` +
		`"preset-address-book-name":"Servers","preset-address-book-alias":"Spoofed"}`
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sysinfo", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "SYSINFO_UPDATED" {
		t.Fatalf("sysinfo %s: HTTP %d %s", id, w.Code, w.Body.String())
	}
}

func entriesIn(db *gorm.DB, id string, collection uint) int64 {
	var n int64
	db.Model(&model.AddressBook{}).Where("id = ? AND collection_id = ?", id, collection).Count(&n)
	return n
}

func TestSysinfoPresetDisabledIgnoresPresetFields(t *testing.T) {
	db := sysinfoFixture(t, false)
	for _, id := range []string{"100", "200", "300"} {
		postSysinfo(t, id)
	}
	for _, id := range []string{"100", "200", "300"} {
		if entriesIn(db, id, 1) != 0 {
			t.Fatalf("device %s must not be added to a book while the option is off", id)
		}
	}
	p := service.AllService.PeerService.FindById("300")
	if p.Alias != "Admin name" {
		t.Fatalf("alias of an existing device changed to %q", p.Alias)
	}
}

func TestSysinfoPresetEnrollsOnlyUnenrolledDevices(t *testing.T) {
	db := sysinfoFixture(t, true)

	// New device and a device known before the option was enabled are enrolled.
	for _, id := range []string{"100", "200"} {
		postSysinfo(t, id)
		if entriesIn(db, id, 1) != 1 {
			t.Fatalf("device %s should be enrolled in the preset book", id)
		}
		if p := service.AllService.PeerService.FindById(id); p.Alias != "Spoofed" || p.AbId != 1 {
			t.Fatalf("device %s: alias %q ab_id %d", id, p.Alias, p.AbId)
		}
	}

	// An enrolled device cannot be renamed or moved by a client report.
	postSysinfo(t, "300")
	if entriesIn(db, "300", 1) != 0 || entriesIn(db, "300", 2) != 1 {
		t.Fatal("enrolled device 300 was moved between books")
	}
	if p := service.AllService.PeerService.FindById("300"); p.Alias != "Admin name" || p.AbId != 2 {
		t.Fatalf("enrolled device 300 changed: alias %q ab_id %d", p.Alias, p.AbId)
	}

	// A device the admin filed before it ever reported is left alone too.
	if err := db.Create(&model.AddressBook{Id: "500", UserId: 1, CollectionId: 2}).Error; err != nil {
		t.Fatal(err)
	}
	postSysinfo(t, "500")
	if entriesIn(db, "500", 1) != 0 || entriesIn(db, "500", 2) != 1 {
		t.Fatal("pre-filed device 500 was moved by its first client report")
	}
	if p := service.AllService.PeerService.FindById("500"); p.RowId == 0 || p.Alias != "" || p.AbId != 0 {
		t.Fatalf("device 500: row %d alias %q ab_id %d", p.RowId, p.Alias, p.AbId)
	}

	// A device already in an admin book with an empty alias is left alone too.
	postSysinfo(t, "400")
	if entriesIn(db, "400", 1) != 0 || entriesIn(db, "400", 2) != 1 {
		t.Fatal("device 400 from an admin book was moved by a client report")
	}
	if p := service.AllService.PeerService.FindById("400"); p.Alias != "" || p.AbId != 0 {
		t.Fatalf("device 400 changed: alias %q ab_id %d", p.Alias, p.AbId)
	}

	// Once enrolled, a repeated report with another alias changes nothing.
	r := gin.New()
	r.POST("/api/sysinfo", (&Peer{}).SysInfo)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sysinfo", strings.NewReader(
		`{"id":"200","uuid":"u200","preset-address-book-name":"Other","preset-address-book-alias":"Again"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if p := service.AllService.PeerService.FindById("200"); p.Alias != "Spoofed" || p.AbId != 1 || entriesIn(db, "200", 2) != 0 {
		t.Fatalf("enrolled device 200 changed on a second report: alias %q ab_id %d", p.Alias, p.AbId)
	}
}
