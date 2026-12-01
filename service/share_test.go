package service

import (
	"testing"
	"time"
)

func TestShareSlotsExpireWithTheShare(t *testing.T) {
	s := &AddressBookService{}
	t.Cleanup(func() { s.DeleteAllShareByWebClientId("1"); s.DeleteAllShareByWebClientId("2") })

	s.AddShareByWebClientId("1", 0)
	if !s.ConsumeShareByWebClientId("1", "default_conn") {
		t.Fatal("non-expiring share slot not usable")
	}
	if s.ConsumeShareByWebClientId("1", "default_conn") {
		t.Fatal("share slot usable twice")
	}

	s.AddShareByWebClientId("2", 3600)
	SharePeerIdsMu.Lock()
	SharePeerIds["2"]["file_transfer"] = time.Now().Add(-time.Second)
	SharePeerIdsMu.Unlock()
	if s.ConsumeShareByWebClientId("2", "file_transfer") {
		t.Fatal("expired share slot still usable")
	}
	if !s.ConsumeShareByWebClientId("2", "terminal") {
		t.Fatal("unexpired share slot not usable")
	}
}
