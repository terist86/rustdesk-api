package service

import (
	"testing"
	"time"
)

func resetShareGrants(t *testing.T) {
	t.Helper()
	shareGrantsMu.Lock()
	prev := shareGrants
	shareGrants = make(map[string][]*shareGrant)
	shareGrantsMu.Unlock()
	t.Cleanup(func() {
		shareGrantsMu.Lock()
		shareGrants = prev
		shareGrantsMu.Unlock()
	})
}

func TestShareSlotsExpireWithTheShare(t *testing.T) {
	resetShareGrants(t)
	s := &AddressBookService{}

	s.AddShareByWebClientId("1", 1, 0)
	if !s.ConsumeShareByWebClientId("1", "default_conn") {
		t.Fatal("non-expiring share slot not usable")
	}
	if s.ConsumeShareByWebClientId("1", "default_conn") {
		t.Fatal("share slot usable twice")
	}

	s.AddShareByWebClientId("2", 2, 3600)
	shareGrantsMu.Lock()
	shareGrants["2"][0].deadline = time.Now().Add(-time.Second)
	shareGrantsMu.Unlock()
	if s.ConsumeShareByWebClientId("2", "file_transfer") {
		t.Fatal("expired share slot still usable")
	}

	s.AddShareByWebClientId("3", 3, -1)
	if s.ConsumeShareByWebClientId("3", "default_conn") {
		t.Fatal("share with a negative expiry opened a slot")
	}
}

func TestSharesOfOnePeerKeepTheirOwnSlots(t *testing.T) {
	resetShareGrants(t)
	s := &AddressBookService{}

	// An expiring share followed by a non-expiring one for the same peer: the
	// second must not extend the first.
	s.AddShareByWebClientId("1", 10, 3600)
	s.AddShareByWebClientId("1", 11, 0)
	shareGrantsMu.Lock()
	shareGrants["1"][0].deadline = time.Now().Add(-time.Second)
	shareGrantsMu.Unlock()
	if !s.ConsumeShareByWebClientId("1", "terminal") {
		t.Fatal("live share 11 not usable")
	}
	if s.ConsumeShareByWebClientId("1", "terminal") {
		t.Fatal("expired share 10 still usable")
	}

	// Removing one share (deleted or expired record) keeps the other's slots.
	s.AddShareByWebClientId("2", 20, 0)
	s.AddShareByWebClientId("2", 21, 0)
	s.RemoveShareGrants(20)
	if !s.ConsumeShareByWebClientId("2", "default_conn") {
		t.Fatal("share 21 lost its slot when share 20 was removed")
	}
	if s.ConsumeShareByWebClientId("2", "default_conn") {
		t.Fatal("removed share 20 still usable")
	}
}
