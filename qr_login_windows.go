package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jchv/go-webview2/pkg/edge"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type qrWindow struct {
	account, route string
	token          string
	source         *edge.ICoreWebView2
	login          bool
	view           *edge.Chromium
}

var qrWindows = map[uintptr]*qrWindow{}
var qrClass uintptr

func addQRAccount() (string, error) {
	a := Account{ID: uid(), Name: fmt.Sprintf("TikTok %d", len(state.Accounts)+1), Kind: "内容", Offset: "+08:00"}
	// Use the first configured subscription node when a subscription is available.
	if len(state.Subscriptions) > 0 {
		core, err := matrixOpenProxyPreview(state.Subscriptions[0].ID)
		if err != nil {
			return "", err
		}
		nodes, err := matrixProxyNodes(core)
		if err != nil {
			return "", err
		}
		a.SubID = state.Subscriptions[0].ID
		a.Node = nodes[0].Name
	}
	state.Accounts = append(state.Accounts, a)
	if err := saveMatrix(); err != nil {
		state.Accounts = state.Accounts[:len(state.Accounts)-1]
		return "", err
	}
	if err := openTikTokQRWindow(a, tiktokQR); err != nil {
		return a.ID, err
	}
	state.Accounts[len(state.Accounts)-1].QRAt = time.Now().UTC().Format(time.RFC3339)
	return a.ID, saveMatrix()
}
func openTikTokQRWindow(a Account, target string) error {
	if _, err := accountProfile(root, a.ID); err != nil {
		return err
	}
	proxy, err := accountProxy(a)
	if err != nil {
		return err
	}
	option, err := browserProxyOption(proxy)
	if err != nil {
		return err
	}
	for h, window := range qrWindows {
		if window.account == a.ID {
			if window.route != option {
				return errors.New("请关闭此账号扫码窗口，再应用新代理")
			}
			window.login = target == tiktokQR
			window.view.Navigate(target)
			call(u, "ShowWindow", h, 1)
			call(u, "SetForegroundWindow", h)
			return nil
		}
	}
	if qrClass == 0 {
		class := wc{Proc: syscall.NewCallback(qrWindowProc), Instance: call(k, "GetModuleHandleW", 0), Cursor: call(u, "LoadCursorW", 0, 32512), Class: p("TikTokQRLoginWindow")}
		qrClass = call(u, "RegisterClassW", uintptr(unsafe.Pointer(&class)))
		if qrClass == 0 {
			return errors.New("无法建立扫码窗口")
		}
	}
	h := call(u, "CreateWindowExW", 0, p("TikTokQRLoginWindow"), p(a.Name+" · TikTok 扫码登录"), 0x02CF0000, 120, 80, 620, 790, 0, 0, call(k, "GetModuleHandleW", 0), 0)
	if h == 0 {
		return errors.New("无法打开扫码窗口")
	}
	window := &qrWindow{account: a.ID, route: option, token: uid() + uid(), login: target == tiktokQR}
	qrWindows[h] = window
	call(u, "ShowWindow", h, 1)
	themeWindow(h)
	view := edge.NewChromium()
	view.DataPath = filepath.Join(root, "qr-profiles", a.ID)
	view.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	old, present := os.LookupEnv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS")
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", option)
	defer func() {
		if present {
			os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", old)
		} else {
			os.Unsetenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS")
		}
	}()
	if !embedQRView(view, h) {
		call(u, "DestroyWindow", h)
		return errors.New("扫码窗口初始化失败")
	}
	window.view = view
	view.NavigationCompletedCallback = func(source *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		window.source = source
	}
	view.MessageCallback = func(message string) {
		if !window.login || len(message) > 16000 || !trustedQRSource(window.source) {
			return
		}
		var identity qrIdentity
		if json.Unmarshal([]byte(message), &identity) != nil || identity.Token != window.token || identity.Type != "tiktok-identity" {
			return
		}
		if err := saveQRIdentity(window.account, identity); err != nil {
			call(u, "SetWindowTextW", h, p(err.Error()))
			return
		}
		window.login = false
		if matrixView != nil {
			matrixView.Eval("refresh().then(()=>toast('TikTok 登录成功，账号资料已更新，会话已保存'))")
		}
		call(u, "SetTimer", h, 71, 1500, 0)
	}
	view.Init(strings.ReplaceAll(qrIdentityScript, "__QR_TOKEN__", window.token))
	view.Resize()
	_ = view.Show()
	view.Navigate(target)
	return nil
}
func qrWindowProc(h, m, wp, lp uintptr) uintptr {
	window := qrWindows[h]
	switch m {
	case 5, 0x18:
		if window != nil && window.view != nil {
			window.view.Resize()
			_ = window.view.Show()
		}
	case 7:
		if window != nil && window.view != nil {
			window.view.Focus()
		}
	case 0x113:
		if wp == 71 {
			call(u, "KillTimer", h, 71)
			call(u, "DestroyWindow", h)
			return 0
		}
	case 2:
		if window != nil && window.view != nil {
			controller := window.view.GetController()
			table := *(**[26]uintptr)(unsafe.Pointer(controller))
			syscall.SyscallN(table[24], uintptr(unsafe.Pointer(controller)))
		}
		delete(qrWindows, h)
		return 0
	}
	return call(u, "DefWindowProcW", h, m, wp, lp)
}

func embedQRView(view *edge.Chromium, h uintptr) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return view.Embed(h) && view.GetController() != nil
}

//go:embed web/qr_identity.txt
var qrIdentityScript string

type qrIdentity struct {
	StatsRead                                bool
	Type, Token, UID, Username, Name, Avatar string
	Followers, Following, Likes, Works       int64
}

func trustedQRSource(source *edge.ICoreWebView2) bool {
	if source == nil {
		return false
	}
	table := *(**[64]uintptr)(unsafe.Pointer(source))
	var raw *uint16
	hr, _, _ := syscall.SyscallN(table[4], uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(&raw)))
	if int32(hr) < 0 || raw == nil {
		return false
	}
	defer call(syscall.NewLazyDLL("ole32.dll"), "CoTaskMemFree", uintptr(unsafe.Pointer(raw)))
	var units []uint16
	for i := 0; i < 4096; i++ {
		v := *(*uint16)(unsafe.Add(unsafe.Pointer(raw), i*2))
		if v == 0 {
			break
		}
		units = append(units, v)
	}
	location, err := url.Parse(syscall.UTF16ToString(units))
	return err == nil && location.Scheme == "https" && location.Host == "www.tiktok.com"
}
func saveQRIdentity(id string, identity qrIdentity) error {
	a := findAccount(id)
	if a == nil || identity.UID == "" || identity.Username == "" || len(identity.UID) > 30 || len(identity.Username) > 120 {
		return errors.New("账号身份无效")
	}
	for _, other := range state.Accounts {
		if other.ID != id && other.UID == identity.UID {
			return errors.New("该 TikTok 账号已在列表中，请使用对应账号窗口")
		}
	}
	if a.UID != "" && a.UID != identity.UID {
		return errors.New("扫码账号与当前绑定账号不一致")
	}
	previous := *a
	a.Name = identity.Name
	a.Username = identity.Username
	a.UID = identity.UID
	a.StatsRead = identity.StatsRead
	a.Avatar = identity.Avatar
	a.Followers = max(0, identity.Followers)
	a.Following = max(0, identity.Following)
	a.Likes = max(0, identity.Likes)
	a.Works = max(0, identity.Works)
	now := time.Now().UTC().Format(time.RFC3339)
	a.LoginVerifiedAt = now
	a.SessionConfirmedAt = now
	if err := saveMatrix(); err != nil {
		*a = previous
		return err
	}
	return nil
}
