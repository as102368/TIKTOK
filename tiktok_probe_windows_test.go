package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTikTokProbeMeasuresSuccessfulResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		time.Sleep(15 * time.Millisecond)
		_, _ = w.Write([]byte(strings.Repeat("x", 65536)))
	}))
	defer server.Close()
	result := measureTikTokResponse(server.Client(), "test", server.URL)
	if result.Error != "" || result.HTTPStatus != 200 || result.Bytes != 65536 || result.Speed <= 0 || result.Delay <= 0 {
		t.Fatalf("bad measurement %+v", result)
	}
}
func TestTikTokProbeReportsBlockedResponseWithoutSuccessRate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "Forbidden", 403) }))
	defer server.Close()
	result := measureTikTokResponse(server.Client(), "test", server.URL)
	if !strings.Contains(result.Error, "403") || result.Speed != 0 || result.HTTPStatus != 403 {
		t.Fatalf("bad blocked measurement %+v", result)
	}
}
func TestTikTokProbeCapsDownloadedBytes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", maxProbeBytes*2)))
	}))
	defer server.Close()
	result := measureTikTokResponse(server.Client(), "test", server.URL)
	if result.Bytes != maxProbeBytes {
		t.Fatalf("download not bounded %+v", result)
	}
}

func TestExistingSubscriptionTikTokMeasurement(t *testing.T) {
	if os.Getenv("TIKTOK_TEST_EXISTING_SUB") != "1" {
		t.Skip("requires local subscription authorization")
	}
	oldState, oldRoot, oldCores := state, root, cores
	t.Cleanup(func() { stopAll(); state, root, cores = oldState, oldRoot, oldCores })
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(base, "TikTokMatrix", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &state); err != nil {
		t.Fatal("cannot load store")
	}
	if len(state.Subscriptions) == 0 {
		t.Skip("no saved subscription")
	}
	wd, _ := os.Getwd()
	state.CorePath = filepath.Join(wd, "bin", "mihomo-windows-amd64-compatible.exe")
	root = t.TempDir()
	cores = map[string]*Core{}
	defer stopAll()
	core, err := matrixOpenProxyPreview(state.Subscriptions[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := matrixProxyNodes(core)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, node := range nodes[:min(2, len(nodes))] {
		names = append(names, node.Name)
	}
	result, err := matrixProbeProxyNodes(state.Subscriptions[0].ID, names)
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range result {
		t.Logf("Node %d: HTTP=%d delay=%dms rate=%.3fMB/s bytes=%d error=%s", i+1, r.HTTPStatus, r.Delay, r.Speed, r.Bytes, r.Error)
	}
	if len(result) != len(names) {
		t.Fatal("missing measurements")
	}
}
func TestSubscriptionSnapshotDisplaysDecryptedURL(t *testing.T) {
	previous := state
	t.Cleanup(func() { state = previous })
	sealed, err := protect("https://example.invalid/subscribe?token=sample", false)
	if err != nil {
		t.Fatal(err)
	}
	state = Store{Subscriptions: []Subscription{{ID: "test", URLProtected: sealed}}}
	data, err := json.Marshal(matrixSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "https://example.invalid/subscribe?token=sample") {
		t.Fatal("saved URL is not visible")
	}
	if strings.Contains(string(data), "URLProtected") {
		t.Fatal("UI received encrypted storage internals")
	}
}
