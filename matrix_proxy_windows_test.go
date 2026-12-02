package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSubscriptionImportRequiresUsableCoreBeforeDownloading(t *testing.T) {
	previous := state
	t.Cleanup(func() { state = previous })
	dir := t.TempDir()
	wrongFile := filepath.Join(dir, "archive.zip")
	if err := os.WriteFile(wrongFile, []byte("archive"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", filepath.Join(dir, "missing.exe"), dir, wrongFile} {
		state = Store{CorePath: path}
		_, err := matrixSaveSubscription(matrixProxyArgs{Name: "test", URL: "https://example.invalid/private-subscription"})
		if err == nil || !strings.Contains(err.Error(), "Mihomo") {
			t.Fatalf("expected actionable core error for %q, got %v", path, err)
		}
		if len(state.Subscriptions) != 0 {
			t.Fatal("invalid import changed subscriptions")
		}
	}
}

func TestMatrixProxyNodeListPreservesTypesAndFiltersBypassNodes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/providers/proxies/subscription" || r.Header.Get("Authorization") != "Bearer local-test" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"proxies":[{"name":"Tokyo / 首选","type":"Vless"},{"name":"internet","type":"Direct"},{"name":" DIRECT ","type":"Vmess"},{"name":"REJECT","type":"Vmess"},{"name":"Seattle","type":"Trojan"},{"name":"Seattle","type":"Trojan"}]}`))
	}))
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	api, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	got, err := matrixProxyNodes(&Core{api: api, secret: "local-test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Name != "Tokyo / 首选" || got[0].Type != "Vless" || got[1].Name != "Seattle" {
		t.Fatalf("unexpected nodes: %#v", got)
	}
}

func TestMatrixProxyBatchUnbindRejectsAnOpenAccountWithoutChangingOthers(t *testing.T) {
	previousStore, previousRoot, previousBrowsers := state, root, accountBrowsers
	t.Cleanup(func() { state, root, accountBrowsers = previousStore, previousRoot, previousBrowsers })
	root = t.TempDir()
	first := Account{ID: strings.Repeat("a", 24), Name: "账号 A", SubID: "source", Node: "Tokyo"}
	second := Account{ID: strings.Repeat("b", 24), Name: "账号 B", SubID: "source", Node: "Seattle"}
	state = Store{Accounts: []Account{first, second}}
	profile, err := accountProfile(root, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	accountBrowsers = map[string]<-chan struct{}{profile: make(chan struct{})}
	err = matrixBindProxyNodes(matrixProxyArgs{AccountIDs: []string{first.ID, second.ID}}, true)
	if err == nil || !strings.Contains(err.Error(), second.Name) {
		t.Fatalf("expected the open browser to block the whole update, got %v", err)
	}
	if state.Accounts[0] != first || state.Accounts[1] != second {
		t.Fatalf("batch changed accounts despite the failed validation: %#v", state.Accounts)
	}
}

func TestMatrixProxyHealthCheckEscapesLiteralProviderNodeName(t *testing.T) {
	const node = "Tokyo / 首选?"
	path := matrixProxyHealthPath(node)
	parsed, err := url.Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(parsed.EscapedPath(), url.PathEscape(node)) || parsed.Query().Get("timeout") != "10000" || parsed.Query().Get("url") != "https://www.tiktok.com/" {
		t.Fatalf("unexpected health check path %q", path)
	}
}
