package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestChromiumKeepsAccountCookiesAcrossRestarts(t *testing.T) {
	if os.Getenv("TIKTOK_TEST_CHROMIUM") != "1" {
		t.Skip("requires a local Chromium browser")
	}
	browser, err := findAccountBrowser("")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkBrowserPolicy(browser); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if value := r.URL.Query().Get("seed"); value == "account-a" || value == "account-b" {
			http.SetCookie(w, &http.Cookie{Name: "matrix_smoke", Value: value, Path: "/", MaxAge: 3600, HttpOnly: true})
			fmt.Fprint(w, "<p>seeded</p>")
			return
		}
		if cookie, err := r.Cookie("matrix_smoke"); err == nil {
			fmt.Fprintf(w, "<p>%s</p>", cookie.Value)
			return
		}
		fmt.Fprint(w, "<p>empty</p>")
	}))
	defer server.Close()
	data := t.TempDir()
	first, err := accountProfile(data, strings.Repeat("a", 24))
	if err != nil {
		t.Fatal(err)
	}
	second, err := accountProfile(data, strings.Repeat("b", 24))
	if err != nil {
		t.Fatal(err)
	}
	visit := func(profile, query, want string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		flags := append([]string{"--headless", "--dump-dom", "--disable-gpu"}, browserArguments(profile, "--no-proxy-server", server.URL+"/"+query)...)
		output, err := exec.CommandContext(ctx, browser.exe, flags...).CombinedOutput()
		if err != nil || !strings.Contains(string(output), "<p>"+want+"</p>") {
			t.Fatalf("browser start for %s returned %s (%v), expected %q", query, output, err, want)
		}
	}
	visit(first, "?seed=account-a", "seeded")
	visit(second, "", "empty")
	visit(second, "?seed=account-b", "seeded")
	visit(first, "", "account-a")
	visit(second, "", "account-b")
}

func TestBrowserProfileMetadataDoesNotLeakAcrossAccounts(t *testing.T) {
	data := t.TempDir()
	first, err := accountProfile(data, strings.Repeat("1", 24))
	if err != nil {
		t.Fatal(err)
	}
	second, err := accountProfile(data, strings.Repeat("2", 24))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(first, 0700); err != nil {
		t.Fatal(err)
	}
	old := browserSession{Browser: "edge", ProxyKey: "first route"}
	if err := saveBrowserSession(first, old); err != nil {
		t.Fatal(err)
	}
	current := browserSession{Browser: "edge", ProxyKey: "second route"}
	if err := saveBrowserSession(first, current); err != nil {
		t.Fatal(err)
	}
	got, err := loadBrowserSession(first)
	if err != nil || got != current {
		t.Fatalf("reloaded session %v, error %v", got, err)
	}
	got, err = loadBrowserSession(second)
	if err != nil || (got != browserSession{}) {
		t.Fatalf("other account session %v, error %v", got, err)
	}
}

func TestAccountBrowserUsesSeparatePersistentProfiles(t *testing.T) {
	root := t.TempDir()
	firstID, secondID := strings.Repeat("a", 24), strings.Repeat("b", 24)
	first, err := accountProfile(root, firstID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := accountProfile(root, secondID)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || first != filepath.Join(root, "profiles", firstID) {
		t.Fatalf("expected distinct profile paths compatible with V2.0, got %q and %q", first, second)
	}
	for _, target := range []string{tiktokQR, tiktokStudio, tiktokStudio + "/upload"} {
		args := browserArguments(first, "--no-proxy-server", target)
		if !slices.Contains(args, "--user-data-dir="+first) || args[len(args)-1] != target {
			t.Fatalf("profile or target missing from %v", args)
		}
		if slices.Contains(args, "--incognito") || slices.Contains(args, "--guest") {
			t.Fatalf("temporary session flags in %v", args)
		}
	}
	if !strings.HasPrefix(tiktokQR, "https://www.tiktok.com/login/qrcode") {
		t.Fatalf("wrong official QR page %q", tiktokQR)
	}
}

func TestAccountProfileRejectsPathsAndEmptyIDs(t *testing.T) {
	for _, id := range []string{"", "..", `..\another`, strings.Repeat("A", 24)} {
		if _, err := accountProfile(t.TempDir(), id); err == nil {
			t.Errorf("expected invalid account ID %q to be rejected", id)
		}
	}
}

func TestBrowserProxyOptionsKeepCredentialsOutOfArguments(t *testing.T) {
	proxy, err := url.Parse("http://user:password@127.0.0.1:7890")
	if err != nil {
		t.Fatal(err)
	}
	option, err := browserProxyOption(proxy)
	if err != nil || option != "--proxy-server=http://127.0.0.1:7890" {
		t.Fatalf("proxy option %q, error %v", option, err)
	}
	proxy.Scheme = "socks5h"
	if _, err := browserProxyOption(proxy); err == nil {
		t.Fatal("Chromium cannot authenticate a SOCKS5 proxy")
	}
	proxy.User = nil
	option, err = browserProxyOption(proxy)
	if err != nil || option != "--proxy-server=socks5://127.0.0.1:7890" {
		t.Fatalf("SOCKS option %q, error %v", option, err)
	}
}
