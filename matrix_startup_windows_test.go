package main

import (
	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestNativeMatrixWebView2Desktop(t *testing.T) {
	if os.Getenv("TIKTOK_TEST_WEBVIEW") != "1" {
		t.Skip("requires visible Windows WebView2")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	version, err := webviewloader.GetInstalledVersion()
	if err != nil || version == "" {
		t.Fatalf("WebView2 Runtime missing: %q %v", version, err)
	}
	t.Logf("Evergreen Runtime %s", version)
	ole := syscall.NewLazyDLL("ole32.dll")
	if hr := call(ole, "CoInitializeEx", 0, 2); int32(hr) < 0 {
		t.Fatalf("CoInitializeEx HRESULT %#x", hr)
	}
	defer call(ole, "CoUninitialize")
	root = t.TempDir()
	state = Store{Accounts: []Account{{ID: strings.Repeat("f", 24), Name: "隔离测试账号", Kind: "内容", Offset: "+08:00"}}}
	instance := call(k, "GetModuleHandleW", 0)
	class := w("MatrixNativeTest")
	windowClass := wc{Proc: syscall.NewCallback(proc), Instance: instance, Class: uintptr(unsafe.Pointer(class))}
	if call(u, "RegisterClassW", uintptr(unsafe.Pointer(&windowClass))) == 0 {
		t.Fatal("cannot register native window class")
	}
	hwnd = call(u, "CreateWindowExW", 0, uintptr(unsafe.Pointer(class)), p("TikTok Matrix Test"), 0x02CF0000, 0, 0, 1200, 800, 0, 0, instance, 0)
	if hwnd == 0 {
		t.Fatal("cannot create isolated native window")
	}
	defer call(u, "DestroyWindow", hwnd)
	call(u, "ShowWindow", hwnd, 4)
	if err := openMatrixWorkspace(); err != nil {
		t.Fatalf("openMatrixWorkspace: %v", err)
	}
	if matrixView.GetController() == nil {
		t.Fatal("WebView2 Controller was not registered")
	}
	t.Log("Native WebView2 controller initialized")
	var report string
	var navigated bool
	recv := matrixView.MessageCallback
	matrixView.MessageCallback = func(msg string) {
		if strings.HasPrefix(msg, "proxy-smoke:") {
			report = msg
			return
		}
		recv(msg)
	}
	matrixView.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, args *edge.ICoreWebView2NavigationCompletedEventArgs) {
		navigated = true
		matrixView.Eval(`(async () => {
       try {
         const snapshot = await api("snapshot", {});
         const nav = document.querySelector('[data-nav="proxy"]');
         if (!nav) throw Error("Proxy sidebar item did not render.");
         nav.click();
         actions.proxyAdd();
         const input = document.querySelector('#modal input[name="url"]');
         if (!input || input.type !== 'text') throw Error('New subscription URL must be plaintext by default.');
         closeModal();
         const status = await api("proxy.status", {});
         const result = snapshot.accounts.length === 1
          && snapshot.accounts[0].Name === "隔离测试账号"
          && status.Configured === false
          && document.querySelector(".matrix-proxy") !== null;
         window.chrome.webview.postMessage(result ? "proxy-smoke:ok" : "proxy-smoke:unexpected data");
       } catch (err) { window.chrome.webview.postMessage("proxy-smoke:" + err.message); }
     })()`)
	}
	call(u, "ShowWindow", hwnd, 4)
	var msg message
	until := time.Now().Add(15 * time.Second)
	for report == "" && time.Now().Before(until) {
		if call(u, "PeekMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1) == 0 {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		call(u, "TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		call(u, "DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
	if report != "proxy-smoke:ok" {
		t.Fatalf("WebView2 didn’t complete the proxy page JS→Go→JS round-trip: navigated=%t report=%q", navigated, report)
	}
	controller := matrixView.GetController()
	vtable := *(**[26]uintptr)(unsafe.Pointer(controller))
	checkVisible := func(want int32) {
		t.Helper()
		var visible int32
		hr, _, _ := syscall.SyscallN(vtable[3], uintptr(unsafe.Pointer(controller)), uintptr(unsafe.Pointer(&visible)))
		if int32(hr) < 0 || visible != want {
			t.Fatalf("controller visibility=%d want=%d HRESULT=%x", visible, want, hr)
		}
	}
	checkVisible(1)
	call(u, "SendMessageW", hwnd, 5, 1, 0)
	checkVisible(0)
	call(u, "SendMessageW", hwnd, 5, 0, 0)
	checkVisible(1)
	bounds, err := controller.GetBounds()
	if err != nil || bounds.Right <= 0 || bounds.Bottom <= 0 {
		t.Fatalf("invalid WebView bounds: %v %v", bounds, err)
	}
	if err := openTikTokQRWindow(state.Accounts[0], "about:blank"); err != nil {
		t.Fatal(err)
	}
	if len(qrWindows) != 1 {
		t.Fatal("QR window did not open")
	}
	for h, w := range qrWindows {
		if w.account != state.Accounts[0].ID || w.view == nil || w.view.DataPath == matrixView.DataPath {
			t.Fatal("account session is not isolated")
		}
		call(u, "DestroyWindow", h)
	}
	if len(qrWindows) != 0 {
		t.Fatal("QR window did not close cleanly")
	}
	t.Log("Opened real WebView2 proxy page and completed synthetic snapshot and proxy.status round-trips")
}
