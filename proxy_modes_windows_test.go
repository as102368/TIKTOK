package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestRuleModePreservesSubscriptionRules(t *testing.T) {
	previous := state
	defer func() { state = previous }()
	state.ProxyMode = "rule"
	payload := "proxies:\n - name: Example\n   type: socks5\n   server: 127.0.0.1\n   port: 9\nproxy-groups:\n - name: Proxy\n   type: select\n   proxies: [Example]\nrules:\n - DOMAIN,example.com,Proxy\n - MATCH,DIRECT\n"
	cfg, err := clashRuntimeConfig(payload, 1234, 1235, "test")
	if err != nil {
		t.Fatal(err)
	}
	rules, ok := cfg["rules"].([]any)
	if !ok || len(rules) != 2 || rules[1] != "MATCH,DIRECT" {
		t.Fatal("subscription rules were replaced")
	}
	if cfg["mode"] != "rule" || len(cfg["proxy-groups"].([]any)) != 2 {
		t.Fatal("rule groups were lost")
	}
}
func TestGlobalModeSelectsAccountBeforeSwitchingMode(t *testing.T) {
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var data map[string]string
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Error(err)
		}
		if r.URL.Path == "/proxies/GLOBAL" && data["name"] != "ACCOUNT" {
			t.Error("wrong global outbound")
		}
		if r.URL.Path == "/configs" && data["mode"] != "global" {
			t.Error("wrong proxy mode")
		}
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.WriteHeader(204)
	}))
	defer server.Close()
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	api, _ := strconv.Atoi(port)
	if err := applyProxyMode(&Core{api: api}, "global"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0] != "PUT /proxies/GLOBAL" || calls[1] != "PATCH /configs" {
		t.Fatalf("mode switch order %v", calls)
	}
}
func TestRejectsInvalidProxyMode(t *testing.T) {
	if err := setProxyMode("invalid"); err == nil {
		t.Fatal("accepted invalid mode")
	}
}
