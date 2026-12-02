package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMatrixSnapshotOmitsProxySecrets(t *testing.T) {
	previous := state
	t.Cleanup(func() { state = previous })
	state = Store{
		Accounts:      []Account{{ID: strings.Repeat("a", 24), Name: "local name", ProxyEncrypted: "secret proxy"}},
		Subscriptions: []Subscription{{ID: "subscription", URLProtected: "secret link", PayloadProtected: "secret contents"}},
	}
	data, err := json.Marshal(matrixSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret") || !strings.Contains(string(data), "local name") {
		t.Fatalf("unexpected UI snapshot: %s", data)
	}
}

func TestMatrixDesktopPageEmbedsOnlyTrustedScripts(t *testing.T) {
	page, err := matrixPage("randomcapability", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"default-src 'none'", "script-src 'nonce-randomcapability'", `nonce="randomcapability"`, `name="matrix-capability"`} {
		if !strings.Contains(page, want) {
			t.Errorf("compiled page missing %q", want)
		}
	}
}
