package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectApplicationAsMihomo(t *testing.T) {
	if err := validateMihomoPath("E:/TikTokMatrix_V2_Windows (1)/TikTokMatrix.exe"); err == nil || !strings.Contains(err.Error(), "Mihomo") {
		t.Fatalf("expected actionable identity check: %v", err)
	}
}
func TestClashRuntimeConfigUsesEmbeddedNodesAndIsolatesControlPlane(t *testing.T) {
	payload := "mixed-port: 7890\nallow-lan: true\nexternal-controller: 0.0.0.0:9090\ntun:\n  enable: true\nproxies:\n - name: LocalTest\n   type: socks5\n   server: 127.0.0.1\n   port: 9\n"
	cfg, err := clashRuntimeConfig(payload, 1234, 1235, "test")
	if err != nil {
		t.Fatal(err)
	}
	if cfg["mixed-port"] != 1234 || cfg["allow-lan"] != false || cfg["external-controller"] != "127.0.0.1:1235" {
		t.Fatalf("isolation keys incorrect")
	}
	if _, ok := cfg["tun"]; ok {
		t.Fatal("remote TUN must not override account isolation")
	}
	if len(cfg["proxies"].([]any)) != 1 {
		t.Fatal("lost subscription node")
	}
}
func TestClashRuntimeConfigRejectsWebpageAndMissingNodes(t *testing.T) {
	for _, payload := range []string{"<html>error</html>", "mixed-port: 7890", "proxies: invalid"} {
		if _, err := clashRuntimeConfig(payload, 1234, 1235, "test"); err == nil {
			t.Errorf("accepted invalid config %q", payload)
		}
	}
}

func TestBundledMihomoLoadsAndSwitchesRealNodes(t *testing.T) {
	if os.Getenv("TIKTOK_TEST_MIHOMO") != "1" {
		t.Skip("requires bundled Windows core")
	}
	oldState, oldRoot, oldCores := state, root, cores
	t.Cleanup(func() { stopAll(); state, root, cores = oldState, oldRoot, oldCores })
	root = t.TempDir()
	cores = map[string]*Core{}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	state = Store{CorePath: filepath.Join(wd, "bin", "mihomo-windows-amd64-compatible.exe")}
	if err := verifyMihomo(state.CorePath); err != nil {
		t.Fatal(err)
	}
	payload := "proxies:\n - name: LocalTest\n   type: socks5\n   server: 127.0.0.1\n   port: 9\n"
	sealed, err := protect(payload, false)
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{ID: "synthetic", PayloadProtected: sealed, Updated: "1"}
	core, err := startCore("test-real", &sub)
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := matrixProxyNodes(core)
	if err != nil || len(nodes) != 1 || nodes[0].Name != "LocalTest" {
		t.Fatalf("real nodes %v: %v", nodes, err)
	}
	if err := selectNode(core, "LocalTest"); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"global", "rule", "direct"} {
		if err := applyProxyMode(core, mode); err != nil {
			t.Fatal(err)
		}
		var running struct{ Mode string }
		if err := coreRequest(core, "GET", "/configs", nil, &running); err != nil || running.Mode != mode {
			t.Fatalf("live mode %s failed: %v %+v", mode, err, running)
		}
		if mode == "global" {
			var group struct{ Now string }
			if err := coreRequest(core, "GET", "/proxies/GLOBAL", nil, &group); err != nil || group.Now != "ACCOUNT" {
				t.Fatal("global mode did not select account outbound")
			}
		}
	}
	dir := core.dir
	stopCore("test-real")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("core workspace not cleaned: %v", err)
	}
}
func TestClashDirtySubscriptionURL(t *testing.T) {
	u, err := normalizeClashSubscriptionURL("https://example.com/subscribe&token=test&flag=1")
	if err != nil || u.Path != "/subscribe" || u.Query().Get("token") != "test" || u.Query().Get("flag") != "1" {
		t.Fatalf("dirty URL normalization failed: %v", err)
	}
}
