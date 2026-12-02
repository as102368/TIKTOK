package main

import (
	"strings"
	"testing"
)

func TestQRIdentityUpdatesOnlyItsAccount(t *testing.T) {
	previous, oldRoot := state, root
	defer func() { state, root = previous, oldRoot }()
	root = t.TempDir()
	state = Store{Accounts: []Account{{ID: strings.Repeat("a", 24), Name: "TikTok 1"}, {ID: strings.Repeat("b", 24), Name: "TikTok 2"}}}
	identity := qrIdentity{UID: "123456789", Username: "example", Name: "Nickname", Followers: 42, StatsRead: true}
	if err := saveQRIdentity(state.Accounts[1].ID, identity); err != nil {
		t.Fatal(err)
	}
	if state.Accounts[0].Name != "TikTok 1" || state.Accounts[1].UID != identity.UID || state.Accounts[1].Followers != 42 || state.Accounts[1].LoginVerifiedAt == "" {
		t.Fatal("identity assigned incorrectly")
	}
	if err := saveQRIdentity(state.Accounts[0].ID, identity); err == nil {
		t.Fatal("accepted duplicate identity")
	}
	identity.UID = "999999999"
	if err := saveQRIdentity(state.Accounts[1].ID, identity); err == nil {
		t.Fatal("replaced bound identity")
	}
}
