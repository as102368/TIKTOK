//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type Subscription struct{ ID, Name, URLProtected, PayloadProtected, Updated string }
type Core struct {
	cmd                                  *exec.Cmd
	port, api                            int
	secret, sub, revision, selected, dir string
	done                                 chan struct{}
}

var cores = map[string]*Core{}
var ph uintptr
var pc = map[int]uintptr{}
var nodes []string
var activeSub string
var proxyAccount string

const (
	subList      = 301
	subName      = 302
	subURL       = 303
	nodeList     = 304
	proxyStatus  = 305
	corePath     = 306
	accountType  = 307
	proxyBinding = 308
)

func pctl(id int, cl, s string, style uintptr, x, y, ww, hh int) uintptr {
	h := handleThemeControl(ph, id, cl, s, style, themeUnits(x), themeUnits(y), themeUnits(ww), themeUnits(hh))
	if id != 0 {
		pc[id] = h
	}
	return h
}
func plabel(id int, s string, role themeRole, x, y, ww, hh int) {
	const noPrefix = 0x0080
	style := uintptr(noPrefix | 0x0200 | 0x4000) // SS_CENTERIMAGE | SS_ENDELLIPSIS
	if id == proxyStatus {
		style = noPrefix // Wrap longer operation updates.
	}
	themeSetRole(pctl(id, "STATIC", s, style, x, y, ww, hh), role)
}
func pbutton(id int, s string, x, y, ww int) uintptr {
	return pctl(id, "BUTTON", s, WS_TABSTOP, x, y, ww, 30)
}
func pset(id int, s string) { call(u, "SetWindowTextW", pc[id], p(s)) }
func pget(id int) string {
	n := call(u, "GetWindowTextLengthW", pc[id])
	b := make([]uint16, n+1)
	call(u, "GetWindowTextW", pc[id], uintptr(unsafe.Pointer(&b[0])), n+1)
	return syscall.UTF16ToString(b)
}
func psend(id int, m, wp, lp uintptr) uintptr { return call(u, "SendMessageW", pc[id], m, wp, lp) }
func pmsg(s string)                           { call(u, "MessageBoxW", ph, p(s), p("订阅与节点"), 0x40) }
func pnote(s string)                          { pset(proxyStatus, s); call(u, "UpdateWindow", pc[proxyStatus]) }
func findSub(id string) *Subscription {
	for i := range state.Subscriptions {
		if state.Subscriptions[i].ID == id {
			return &state.Subscriptions[i]
		}
	}
	return nil
}
func findAccount(id string) *Account {
	for i := range state.Accounts {
		if state.Accounts[i].ID == id {
			return &state.Accounts[i]
		}
	}
	return nil
}
func currentSub() *Subscription {
	i := int(psend(subList, 0x188, 0, 0))
	if i < 0 || i >= len(state.Subscriptions) {
		return nil
	}
	return &state.Subscriptions[i]
}
func refreshSubs(selected string) {
	psend(subList, 0x184, 0, 0)
	for i, s := range state.Subscriptions {
		psend(subList, 0x180, 0, p(s.Name+" | "+s.Updated))
		if s.ID == selected {
			psend(subList, 0x186, uintptr(i), 0)
		}
	}
	if s := currentSub(); s != nil {
		pset(subName, s.Name)
		v, _ := protect(s.URLProtected, true)
		pset(subURL, v)
	}
}
func clearNodes() { nodes = nil; activeSub = ""; psend(nodeList, 0x184, 0, 0) }
func getSubscription(raw string) (string, error) {
	v, e := normalizeClashSubscriptionURL(raw)
	if e != nil || v.Scheme != "https" || v.Hostname() == "" || v.User != nil {
		return "", fmt.Errorf("请输入 HTTPS 订阅链接")
	}
	c := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(r *http.Request, prev []*http.Request) error {
		if r.URL.Scheme != "https" || len(prev) >= 5 {
			return fmt.Errorf("不安全的重定向")
		}
		return nil
	}}
	req, _ := http.NewRequest("GET", v.String(), nil)
	req.Header.Set("User-Agent", "clash-verge/v2.4.5")
	resp, e := c.Do(req)
	if e != nil {
		return "", fmt.Errorf("订阅下载失败，请检查网络和链接")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("订阅返回 HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 16<<20+1))
	if e != nil || len(b) > 16<<20 || len(bytes.TrimSpace(b)) == 0 {
		return "", fmt.Errorf("订阅为空、过大或下载失败")
	}
	low := strings.ToLower(strings.TrimSpace(string(b)))
	if strings.HasPrefix(low, "<") || strings.HasPrefix(low, "{") && !strings.Contains(low, "\"proxies\"") {
		return "", fmt.Errorf("订阅返回网页或非节点配置")
	}
	return string(b), nil
}
func saveSub(update bool) {
	n := strings.TrimSpace(pget(subName))
	raw := strings.TrimSpace(pget(subURL))
	if n == "" {
		pmsg("请填写订阅名称")
		return
	}
	var s *Subscription
	if update {
		s = currentSub()
		if s == nil {
			pmsg("请选择订阅")
			return
		}
	}
	pnote("正在下载订阅…")
	data, e := getSubscription(raw)
	if e != nil {
		pnote(e.Error())
		pmsg(e.Error())
		return
	}
	ep, e := protect(data, false)
	if e != nil {
		pmsg(e.Error())
		return
	}
	eu, e := protect(raw, false)
	if e != nil {
		pmsg(e.Error())
		return
	}
	candidate := Subscription{ID: uid(), Name: n, URLProtected: eu, PayloadProtected: ep, Updated: time.Now().Format("2006-01-02 15:04:05") + "/" + uid()[:6]}
	if s != nil {
		candidate.ID = s.ID
	}
	pnote("正在验证订阅节点…")
	c, e := startCore("validate-"+proxyAccount, &candidate)
	if e == nil {
		_, e = listNodes(c)
	}
	stopCore("validate-" + proxyAccount)
	if e != nil {
		pnote("订阅验证失败，原订阅未修改")
		pmsg(e.Error())
		return
	}
	if s == nil {
		state.Subscriptions = append(state.Subscriptions, candidate)
	} else {
		*s = candidate
	}
	id := candidate.ID
	save()
	clearNodes()
	refreshSubs(id)
	pnote("订阅已下载；点击加载节点验证内核解析")
}
func freePort() (int, error) {
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return 0, e
	}
	p := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return p, nil
}
func stopCore(id string) {
	c := cores[id]
	if c == nil {
		return
	}
	delete(cores, id)
	_ = c.cmd.Process.Kill()
	select {
	case <-c.done:
	case <-time.After(time.Second):
	}
	_ = os.RemoveAll(c.dir)
}
func stopAll() {
	for id := range cores {
		stopCore(id)
	}
}
func coreRequest(c *Core, method, path string, body any, out any) error {
	var b []byte
	if body != nil {
		b, _ = json.Marshal(body)
	}
	r, e := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", c.api, path), bytes.NewReader(b))
	if e != nil {
		return e
	}
	r.Header.Set("Authorization", "Bearer "+c.secret)
	r.Header.Set("Content-Type", "application/json")
	cl := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer cl.CloseIdleConnections()
	resp, e := cl.Do(r)
	if e != nil {
		return fmt.Errorf("Mihomo 控制端不可达")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Mihomo API HTTP %d", resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out)
	}
	return nil
}
func coreAlive(c *Core) bool {
	if c == nil {
		return false
	}
	select {
	case <-c.done:
		return false
	default:
		return true
	}
}
func startCore(id string, s *Subscription) (*Core, error) {
	if old := cores[id]; coreAlive(old) && old.sub == s.ID && old.revision == s.Updated {
		return old, nil
	}
	stopCore(id)
	exe := state.CorePath
	if exe == "" {
		return nil, fmt.Errorf("请先选择官方 Mihomo Windows 可执行文件")
	}
	if e := verifyMihomo(exe); e != nil {
		return nil, e
	}
	payload, e := protect(s.PayloadProtected, true)
	if e != nil {
		return nil, fmt.Errorf("订阅无法解密")
	}
	pp, e := freePort()
	if e != nil {
		return nil, e
	}
	ap, e := freePort()
	if e != nil {
		return nil, e
	}
	for pp == ap {
		ap, e = freePort()
		if e != nil {
			return nil, e
		}
	}
	dir, e := os.MkdirTemp(root, "mihomo-")
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir)
		}
	}()
	if e = os.WriteFile(filepath.Join(dir, "provider.yaml"), []byte(payload), 0600); e != nil {
		return nil, e
	}
	secret := uid() + uid()
	cfg, e := clashRuntimeConfig(payload, pp, ap, secret)
	if e != nil {
		return nil, e
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	f := filepath.Join(dir, "config.yaml")
	if e = os.WriteFile(f, b, 0600); e != nil {
		return nil, e
	}
	if e = prepareGeoData(dir); e != nil {
		return nil, e
	}
	if e = validateClashConfig(exe, dir, f); e != nil {
		return nil, e
	}
	cmd := exec.Command(exe, "-d", dir, "-f", f)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if e = cmd.Start(); e != nil {
		return nil, fmt.Errorf("Mihomo 启动失败")
	}
	c := &Core{cmd: cmd, port: pp, api: ap, secret: secret, sub: s.ID, revision: s.Updated, dir: dir, done: make(chan struct{})}
	cores[id] = c
	ok = true
	go func() { _ = cmd.Wait(); close(c.done) }()
	for i := 0; i < 30; i++ {
		if !coreAlive(c) {
			break
		}
		var v map[string]any
		if coreRequest(c, "GET", "/version", nil, &v) == nil {
			if err := applyProxyMode(c, effectiveProxyMode()); err != nil {
				stopCore(id)
				return nil, err
			}
			return c, nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	stopCore(id)
	return nil, fmt.Errorf("Mihomo 未就绪；请确认内核版本及订阅包含兼容节点")
}
func listNodes(c *Core) ([]string, error) {
	nodes, err := matrixProxyNodes(c)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, node.Name)
	}
	return result, nil
}
func selectNode(c *Core, n string) error {
	ns, e := listNodes(c)
	if e != nil {
		return e
	}
	found := false
	for _, v := range ns {
		if v == n {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("节点不存在，需重新选择")
	}
	if e = coreRequest(c, "PUT", "/proxies/ACCOUNT", map[string]string{"name": n}, nil); e != nil {
		return e
	}
	var d struct{ Now string }
	if e = coreRequest(c, "GET", "/proxies/ACCOUNT", nil, &d); e != nil || d.Now != n {
		return fmt.Errorf("节点未成功选中")
	}
	c.selected = n
	return nil
}
func accountProxy(a Account) (*url.URL, error) {
	if a.SubID == "" {
		raw, e := protect(a.ProxyEncrypted, true)
		if e != nil {
			return nil, e
		}
		return proxyURL(raw)
	}
	s := findSub(a.SubID)
	if s == nil || a.Node == "" {
		return nil, fmt.Errorf("订阅或节点缺失；请重新绑定，不会直连")
	}
	c, e := startCore(a.ID, s)
	if e != nil {
		return nil, e
	}
	if c.selected != a.Node {
		if e = selectNode(c, a.Node); e != nil {
			return nil, e
		}
	}
	return url.Parse(fmt.Sprintf("http://127.0.0.1:%d", c.port))
}
func loadNodes() {
	a := findAccount(proxyAccount)
	s := currentSub()
	if a == nil || s == nil {
		pmsg("请先选择账号和订阅")
		return
	}
	clearNodes()
	pnote("正在加载 Mihomo 节点…")
	c, e := startCore("preview-"+a.ID, s)
	if e == nil {
		nodes, e = listNodes(c)
	}
	if e != nil {
		pnote(e.Error())
		pmsg(e.Error())
		return
	}
	activeSub = s.ID
	for i, n := range nodes {
		psend(nodeList, 0x180, 0, p(n))
		if a.SubID == s.ID && a.Node == n {
			psend(nodeList, 0x186, uintptr(i), 0)
		}
	}
	pnote(fmt.Sprintf("已加载 %d 个节点；选择后绑定账号", len(nodes)))
}
func nodeSelected() (string, bool) {
	i := int(psend(nodeList, 0x188, 0, 0))
	if i < 0 || i >= len(nodes) {
		pmsg("请先加载并选择节点")
		return "", false
	}
	return nodes[i], true
}
func bindNode() {
	n, ok := nodeSelected()
	if !ok {
		return
	}
	a := findAccount(proxyAccount)
	s := findSub(activeSub)
	if a == nil || s == nil {
		return
	}
	c := cores["preview-"+a.ID]
	if !coreAlive(c) || c.sub != s.ID || c.revision != s.Updated {
		pmsg("节点列表已过期，请重新加载")
		return
	}
	if !pconfirm("确认已退出该账号的浏览器窗口？绑定新节点后需重新打开浏览器。") {
		return
	}
	c, e := startCore(a.ID, s)
	if e != nil {
		pmsg(e.Error())
		return
	}
	if e = selectNode(c, n); e != nil {
		stopCore(a.ID)
		pmsg(e.Error())
		return
	}
	a.SubID = s.ID
	a.Node = n
	save()
	pset(proxyBinding, proxyBindingText(a.Node))
	pnote("当前账号已绑定：" + n)
	refreshAcc()
}
func delayNode() {
	n, ok := nodeSelected()
	if !ok {
		return
	}
	c := cores["preview-"+proxyAccount]
	if !coreAlive(c) || c.sub != activeSub {
		pmsg("请重新加载节点")
		return
	}
	pnote("正在测试所选节点…")
	var d struct{ Delay int }
	q := url.Values{"url": []string{"https://cp.cloudflare.com/generate_204"}, "timeout": []string{"5000"}}
	e := coreRequest(c, "GET", "/providers/proxies/subscription/"+url.PathEscape(n)+"/healthcheck?"+q.Encode(), nil, &d)
	if e != nil || d.Delay <= 0 {
		pnote("延迟检测失败；不代表账号登录状态")
		return
	}
	pnote(n + " · " + strconv.Itoa(d.Delay) + " ms（测试站点）")
}
func proxyBindingText(node string) string {
	if node == "" {
		return "当前绑定：未绑定订阅节点"
	}
	return "当前绑定：" + node
}

func proxyBox(x, y, width, height int) themeRect {
	return themeBox(themeUnits(x), themeUnits(y), themeUnits(width), themeUnits(height))
}

func proxyWindowBounds(style uintptr) themeRect {
	bounds := proxyBox(0, 0, 880, 632)
	u.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&bounds)), style, 0, 0)
	width, height := bounds.Right-bounds.Left, bounds.Bottom-bounds.Top
	var owner themeRect
	u.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&owner)))
	x, y := (owner.Left+owner.Right-width)/2, (owner.Top+owner.Bottom-height)/2

	var info struct {
		Size         uint32
		Bounds, Work themeRect
		Flags        uint32
	}
	info.Size = uint32(unsafe.Sizeof(info))
	monitor := call(u, "MonitorFromWindow", hwnd, 2)
	if result, _, _ := u.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info))); result != 0 {
		x = max(info.Work.Left, min(x, info.Work.Right-width))
		y = max(info.Work.Top, min(y, info.Work.Bottom-height))
	}
	return themeRect{Left: x, Top: y, Right: x + width, Bottom: y + height}
}

func showProxy() {
	if ai < 0 || ai >= len(state.Accounts) {
		msg("请先新增并保存账号")
		return
	}
	if ph != 0 {
		call(u, "SetForegroundWindow", ph)
		return
	}
	a := &state.Accounts[ai]
	proxyAccount = a.ID
	ins := call(k, "GetModuleHandleW", 0)
	cl := w("TikTokMatrixProxyPanel")
	c := wc{Proc: syscall.NewCallback(proxyProc), Instance: ins, Cursor: call(u, "LoadCursorW", 0, 32512), Class: uintptr(unsafe.Pointer(cl))}
	call(u, "RegisterClassW", uintptr(unsafe.Pointer(&c)))
	const style = 0x00CA0000 | 0x02000000 // Caption, system menu, minimize, clip children.
	box := proxyWindowBounds(style)
	ph = call(u, "CreateWindowExW", 0, uintptr(unsafe.Pointer(cl)), p("订阅与节点 · "+a.Name), style,
		uintptr(box.Left), uintptr(box.Top), uintptr(box.Right-box.Left), uintptr(box.Bottom-box.Top), hwnd, 0, ins, 0)
	if ph == 0 {
		return
	}
	pc = map[int]uintptr{}
	call(u, "EnableWindow", hwnd, 0)
	themeWindow(ph)
	themeSetPanels(ph, []themeRect{
		proxyBox(20, 78, 840, 75),
		proxyBox(20, 165, 414, 293),
		proxyBox(446, 165, 414, 293),
		proxyBox(20, 470, 840, 69),
		proxyBox(20, 551, 840, 65),
	})

	plabel(0, "订阅与节点", themeTitle, 20, 14, 840, 33)
	plabel(0, "当前账号："+a.Name, themeMuted, 20, 49, 840, 22)

	plabel(0, "Mihomo 内核（官方 Windows 64 位）", themePanelHeading, 34, 86, 650, 24)
	themeSetRole(pctl(corePath, "EDIT", state.CorePath, WS_BORDER|0x800|0x80, 34, 112, 658, 30), themeInputMuted)
	pbutton(310, "选择内核 EXE", 702, 112, 144)

	plabel(0, "订阅", themePanelHeading, 34, 175, 386, 24)
	pctl(subList, "LISTBOX", "", WS_BORDER|WS_VSCROLL|1|WS_TABSTOP, 34, 204, 386, 91)
	plabel(0, "订阅名称", themePanelMuted, 34, 302, 386, 20)
	pctl(subName, "EDIT", "", WS_BORDER|WS_TABSTOP|0x80, 34, 323, 386, 28)
	plabel(0, "HTTPS 订阅链接（加密保存）", themePanelMuted, 34, 361, 386, 20)
	pctl(subURL, "EDIT", "", WS_BORDER|WS_TABSTOP|0x80|0x20, 34, 382, 386, 28)
	themeSetRole(pbutton(311, "导入新订阅", 34, 418, 124), themePrimary)
	pbutton(312, "更新订阅", 166, 418, 124)
	themeSetRole(pbutton(313, "删除订阅", 298, 418, 122), themeDanger)

	plabel(0, "节点", themePanelHeading, 460, 175, 242, 24)
	pctl(nodeList, "LISTBOX", "", WS_BORDER|WS_VSCROLL|WS_HSCROLL|1|WS_TABSTOP, 460, 204, 386, 206)
	pbutton(314, "加载节点", 460, 418, 112)
	themeSetRole(pbutton(315, "绑定 / 切换节点", 580, 418, 147), themePrimary)
	pbutton(316, "测试延迟", 735, 418, 111)

	plabel(0, "账号类型（TikTok）", themePanelMuted, 34, 477, 340, 20)
	pctl(accountType, "EDIT", a.Kind, WS_BORDER|WS_TABSTOP|0x80, 34, 499, 195, 30)
	pbutton(317, "保存账号类型", 237, 499, 142)
	pbutton(318, "解除订阅绑定", 387, 499, 148)
	themeSetRole(pbutton(319, "TikTok 扫码登录", 648, 499, 198), themeAction)

	plabel(proxyBinding, proxyBindingText(a.Node), themePanelText, 34, 558, 812, 21)
	plabel(proxyStatus, "选择订阅后可加载节点。", themePanelMuted, 34, 579, 812, 36)
	refreshSubs(a.SubID)
	call(u, "ShowWindow", ph, 1)
	if state.CorePath == "" {
		call(u, "SetFocus", pc[310])
	} else if len(state.Subscriptions) > 0 {
		call(u, "SetFocus", pc[subList])
	} else {
		call(u, "SetFocus", pc[subName])
	}
}
func proxyProc(h, m, wp, lp uintptr) uintptr {
	if result, handled := themeMessage(h, m, wp, lp); handled {
		return result
	}
	switch m {
	case 0x111:
		id := int(wp & 65535)
		notify := int(wp >> 16 & 65535)
		switch id {
		case subList:
			if notify == 1 {
				clearNodes()
				if s := currentSub(); s != nil {
					pset(subName, s.Name)
					v, _ := protect(s.URLProtected, true)
					pset(subURL, v)
				}
			}
		case 310:
			old := hwnd
			hwnd = ph
			fs := pick(false, false, "Mihomo EXE|*.exe|")
			hwnd = old
			if len(fs) > 0 {
				if !pconfirm("更换内核将停止所有账号代理，请先关闭所有账号浏览器。继续？") {
					return 0
				}
				stopAll()
				state.CorePath = fs[0]
				pset(corePath, fs[0])
				save()
				clearNodes()
				pnote("内核路径已保存")
			}
		case 311:
			saveSub(false)
		case 312:
			saveSub(true)
		case 313:
			if s := currentSub(); s != nil {
				for _, a := range state.Accounts {
					if a.SubID == s.ID {
						pmsg("此订阅仍被账号使用，请先解除绑定")
						return 0
					}
				}
				if pconfirm("删除订阅？") {
					for i, v := range state.Subscriptions {
						if v.ID == s.ID {
							state.Subscriptions = append(state.Subscriptions[:i], state.Subscriptions[i+1:]...)
							break
						}
					}
					save()
					clearNodes()
					refreshSubs("")
				}
			}
		case 314:
			loadNodes()
		case 315:
			bindNode()
		case 316:
			delayNode()
		case 317:
			if a := findAccount(proxyAccount); a != nil {
				v := strings.TrimSpace(pget(accountType))
				if v != "内容" {
					pmsg("请填写 内容")
					return 0
				}
				a.Kind = v
				save()
				refreshAcc()
				pnote("账号类型已保存")
			}
		case 318:
			if a := findAccount(proxyAccount); a != nil && pconfirm("解除后将恢复手工代理设置；若手工代理为空，则恢复直连。确认？") {
				stopCore(a.ID)
				a.SubID = ""
				a.Node = ""
				save()
				clearNodes()
				refreshAcc()
				pset(proxyBinding, proxyBindingText(a.Node))
				pnote("已解除绑定")
			}
		case 319:
			browserTarget(tiktokQR)
		}
		return 0
	case 2:
		stopCore("preview-" + proxyAccount)
		ph = 0
		call(u, "EnableWindow", hwnd, 1)
		call(u, "SetForegroundWindow", hwnd)
		return 0
	}
	return call(u, "DefWindowProcW", h, m, wp, lp)
}

func pconfirm(s string) bool { return call(u, "MessageBoxW", ph, p(s), p("确认"), 0x24) == 6 }
