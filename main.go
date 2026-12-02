//go:build windows

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var u = syscall.NewLazyDLL("user32.dll")
var k = syscall.NewLazyDLL("kernel32.dll")
var g = syscall.NewLazyDLL("gdi32.dll")
var cd = syscall.NewLazyDLL("comdlg32.dll")
var crypt = syscall.NewLazyDLL("crypt32.dll")

func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	r, _, _ := d.NewProc(n).Call(a...)
	return r
}
func w(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}
func p(s string) uintptr { return uintptr(unsafe.Pointer(w(s))) }

const WS_CHILD = 0x40000000
const WS_VISIBLE = 0x10000000
const WS_TABSTOP = 0x10000
const WS_BORDER = 0x800000
const WS_VSCROLL = 0x200000
const WS_HSCROLL = 0x100000

var hwnd, font uintptr
var controls = map[int]uintptr{}
var root string
var state Store
var ai = -1
var visible []int
var busy bool
var tasks = make(chan func(), 32)

type Account struct {
	StatsRead                                           bool
	ID, Name, ProxyEncrypted, Offset, Kind, SubID, Node string
	Username, UID, Region, QRAt, SessionConfirmedAt     string
	Avatar, LoginVerifiedAt                             string
	Followers, Following, Likes, Works                  int64
}
type Video struct{ ID, Account, Path, Title, Caption, Tags, Schedule, Status string }
type Store struct {
	Accounts       []Account
	Videos         []Video
	Subscriptions  []Subscription
	CorePath       string
	ProxyMode      string
	Library        map[string]MediaDetails
	LibraryImports []MediaImportRecord
	LegacyCommerce json.RawMessage `json:"Shop,omitempty"`
	Analytics      map[string]MatrixAnalytics
	Settings       MatrixSettings
}
type blob struct {
	Size uint32
	Data *byte
}

func protect(s string, decrypt bool) (string, error) {
	if s == "" {
		return "", nil
	}
	b := []byte(s)
	if decrypt {
		var e error
		b, e = base64.StdEncoding.DecodeString(s)
		if e != nil {
			return "", e
		}
	}
	in := blob{uint32(len(b)), &b[0]}
	out := blob{}
	var r uintptr
	if decrypt {
		r = call(crypt, "CryptUnprotectData", uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	} else {
		r = call(crypt, "CryptProtectData", uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	}
	if r == 0 {
		return "", fmt.Errorf("Windows 凭据保护失败")
	}
	defer call(k, "LocalFree", uintptr(unsafe.Pointer(out.Data)))
	v := unsafe.Slice(out.Data, int(out.Size))
	if decrypt {
		return string(v), nil
	}
	return base64.StdEncoding.EncodeToString(v), nil
}
func save() {
	if e := saveMatrix(); e != nil {
		msg("保存失败：" + e.Error())
	}
}
func uid() string { var b [12]byte; _, _ = rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func msg(s string) {
	owner := hwnd
	if ph != 0 {
		owner = ph
	}
	call(u, "MessageBoxW", owner, p(s), p("TikTok Matrix"), 0x40)
}
func confirm(s string) bool { return call(u, "MessageBoxW", hwnd, p(s), p("确认"), 0x24) == 6 }
func set(id int, s string)  { call(u, "SetWindowTextW", controls[id], p(s)) }
func get(id int) string {
	n := call(u, "GetWindowTextLengthW", controls[id])
	b := make([]uint16, n+1)
	call(u, "GetWindowTextW", controls[id], uintptr(unsafe.Pointer(&b[0])), n+1)
	return syscall.UTF16ToString(b)
}
func send(id int, m, wp, lp uintptr) uintptr { return call(u, "SendMessageW", controls[id], m, wp, lp) }
func add(id int, s string)                   { send(id, 0x180, 0, p(s)) }
func label(s string, x, y, ww, hh int)       { ctl(0, "STATIC", s, 0, x, y, ww, hh) }
func ctl(id int, cl, s string, style uintptr, x, y, ww, hh int) uintptr {
	h := handleThemeControl(hwnd, id, cl, s, style, x, y, ww, hh)
	if id != 0 {
		controls[id] = h
	}
	return h
}
func button(id int, s string, x, y, ww int) { ctl(id, "BUTTON", s, WS_TABSTOP, x, y, ww, 29) }
func edit(id int, s string, x, y, ww, hh int, multi bool) {
	style := uintptr(WS_BORDER | WS_TABSTOP | 0x80)
	if multi {
		style = WS_BORDER | WS_TABSTOP | WS_VSCROLL | 4 | 0x40 | 0x1000
	}
	ctl(id, "EDIT", s, style, x, y, ww, hh)
}

const (
	accList      = 101
	nameEdit     = 102
	proxyEdit    = 103
	offsetEdit   = 104
	tokenEdit    = 105
	videoList    = 201
	titleEdit    = 202
	capEdit      = 203
	tagsEdit     = 204
	dateEdit     = 205
	intervalEdit = 206
	statusText   = 207
)

func status(s string) { set(statusText, s) }
func refreshAcc() {
	send(accList, 0x184, 0, 0)
	for _, a := range state.Accounts {
		add(accList, a.Name+" ["+a.Kind+"] UTC"+a.Offset)
	}
	if ai >= 0 && ai < len(state.Accounts) {
		send(accList, 0x186, uintptr(ai), 0)
		loadAcc()
	} else {
		ai = -1
		set(nameEdit, "")
		set(proxyEdit, "")
		set(offsetEdit, "+08:00")
		set(tokenEdit, "")
		set(titleEdit, "")
		set(capEdit, "")
		set(tagsEdit, "")
		status("就绪")
		refreshVideos()
	}
}
func loadAcc() {
	if ai < 0 || ai >= len(state.Accounts) {
		return
	}
	a := state.Accounts[ai]
	set(nameEdit, a.Name)
	v, e := protect(a.ProxyEncrypted, true)
	set(proxyEdit, v)
	if e != nil {
		status("代理凭据无法解密；请重新输入")
	}
	set(offsetEdit, a.Offset)
	set(tokenEdit, "")
	set(titleEdit, "")
	set(capEdit, "")
	set(tagsEdit, "")
	refreshVideos()
}
func refreshVideos() {
	defer syncDarkWorkspaceEmpty()
	updateAccountSession()
	send(videoList, 0x184, 0, 0)
	visible = nil
	if ai < 0 || ai >= len(state.Accounts) {
		return
	}
	for i, v := range state.Videos {
		if v.Account != state.Accounts[ai].ID {
			continue
		}
		visible = append(visible, i)
		sc := v.Schedule
		if sc == "" {
			sc = "未排期"
		}
		add(videoList, fmt.Sprintf("%s   |   %s   |   %s   |   %s", sc, v.Status, filepath.Base(v.Path), strings.ReplaceAll(v.Title, "\n", " ")))
	}
	status(fmt.Sprintf("%s · %d 个视频", state.Accounts[ai].Name, len(visible)))
}
func chosen() []int {
	var out []int
	for j, i := range visible {
		if send(videoList, 0x187, uintptr(j), 0) == 1 {
			out = append(out, i)
		}
	}
	return out
}
func selectOne() {
	xs := chosen()
	if len(xs) != 1 {
		return
	}
	v := state.Videos[xs[0]]
	set(titleEdit, v.Title)
	set(capEdit, v.Caption)
	set(tagsEdit, v.Tags)
	if v.Schedule != "" {
		set(dateEdit, v.Schedule)
	}
}
func proxyURL(s string) (*url.URL, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	v, e := url.Parse(strings.TrimSpace(s))
	if e != nil || v.Hostname() == "" || v.Port() == "" || v.Path != "" || v.RawQuery != "" || v.Fragment != "" {
		return nil, fmt.Errorf("代理格式错误：请填写协议://主机:端口")
	}
	switch v.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil, fmt.Errorf("仅支持 HTTP、HTTPS 和 SOCKS5")
	}
	n, e := strconv.Atoi(v.Port())
	if e != nil || n < 1 || n > 65535 {
		return nil, fmt.Errorf("端口无效")
	}
	return v, nil
}
func validOffset(s string) bool {
	if len(s) != 6 || (s[0] != '+' && s[0] != '-') || s[3] != ':' {
		return false
	}
	for _, index := range [...]int{1, 2, 4, 5} {
		if s[index] < '0' || s[index] > '9' {
			return false
		}
	}
	h, e := strconv.Atoi(s[1:3])
	m, e2 := strconv.Atoi(s[4:])
	return e == nil && e2 == nil && h <= 14 && m >= 0 && m < 60 && (h < 14 || m == 0)
}
func saveAccount(new bool) {
	n := strings.TrimSpace(get(nameEdit))
	if n == "" {
		msg("请输入账号名称")
		return
	}
	o := get(offsetEdit)
	if !validOffset(o) {
		msg("时区应为 +08:00 或 -05:00 格式")
		return
	}
	pr := get(proxyEdit)
	if _, e := proxyURL(pr); e != nil {
		msg(e.Error())
		return
	}
	encrypted, e := protect(pr, false)
	if e != nil {
		msg(e.Error())
		return
	}
	if new || ai < 0 {
		state.Accounts = append(state.Accounts, Account{ID: uid(), Name: n, ProxyEncrypted: encrypted, Offset: o, Kind: "内容"})
		ai = len(state.Accounts) - 1
	} else {
		a := &state.Accounts[ai]
		a.Name = n
		a.ProxyEncrypted = encrypted
		a.Offset = o
	}
	save()
	refreshAcc()
}

// Native Windows file dialog; selected files are returned as absolute paths.
type ofn struct {
	Size                                         uint32
	Owner, Instance, Filter, CustomFilter        uintptr
	MaxCustomFilter, FilterIndex                 uint32
	File                                         uintptr
	MaxFile                                      uint32
	FileTitle                                    uintptr
	MaxFileTitle                                 uint32
	InitialDir, Title                            uintptr
	Flags                                        uint32
	FileOffset, FileExtension                    uint16
	DefExt, CustomData, Hook, Template, Reserved uintptr
	Reserved2, FlagsEx                           uint32
}

func pick(multi, writing bool, filter string) []string {
	buf := make([]uint16, 32768)
	f := syscall.StringToUTF16(strings.ReplaceAll(filter, "|", "\x01"))
	for i := range f {
		if f[i] == 1 {
			f[i] = 0
		}
	}
	f = append(f, 0)
	o := ofn{Size: uint32(unsafe.Sizeof(ofn{})), Owner: hwnd, Filter: uintptr(unsafe.Pointer(&f[0])), FilterIndex: 1, File: uintptr(unsafe.Pointer(&buf[0])), MaxFile: uint32(len(buf)), Flags: 0x80000 | 0x800 | 0x8}
	if multi {
		o.Flags |= 0x200 | 0x1000
	}
	fn := "GetOpenFileNameW"
	if writing {
		fn = "GetSaveFileNameW"
		o.Flags |= 2
		o.DefExt = p("csv")
	}
	r := call(cd, fn, uintptr(unsafe.Pointer(&o)))
	runtime.KeepAlive(f)
	if r == 0 {
		return nil
	}
	var parts []string
	for start, i := 0, 0; i < len(buf); i++ {
		if buf[i] == 0 {
			if i == start {
				break
			}
			parts = append(parts, syscall.UTF16ToString(buf[start:i]))
			start = i + 1
		}
	}
	if len(parts) > 1 {
		for i := 1; i < len(parts); i++ {
			parts[i] = filepath.Join(parts[0], parts[i])
		}
		return parts[1:]
	}
	return parts
}
func importVideos() {
	if ai < 0 {
		msg("请先添加账号")
		return
	}
	paths := pick(true, false, "视频|*.mp4;*.mov;*.webm;*.m4v;*.avi|所有文件|*.*|")
	seen := map[string]bool{}
	a := state.Accounts[ai].ID
	for _, v := range state.Videos {
		if v.Account == a {
			seen[strings.ToLower(v.Path)] = true
		}
	}
	for _, f := range paths {
		if seen[strings.ToLower(f)] {
			continue
		}
		seen[strings.ToLower(f)] = true
		state.Videos = append(state.Videos, Video{ID: uid(), Account: a, Path: f, Title: strings.TrimSuffix(filepath.Base(f), filepath.Ext(f)), Status: "待排期"})
	}
	save()
	refreshVideos()
}
func openFile(path string) {
	call(syscall.NewLazyDLL("shell32.dll"), "ShellExecuteW", hwnd, p("open"), p(path), 0, 0, 1)
}
func clip(s string) {
	b := syscall.StringToUTF16(strings.ReplaceAll(s, "\x00", ""))
	if call(u, "OpenClipboard", hwnd) == 0 {
		return
	}
	defer call(u, "CloseClipboard")
	call(u, "EmptyClipboard")
	h := call(k, "GlobalAlloc", 2, uintptr(len(b)*2))
	if h == 0 {
		return
	}
	q := call(k, "GlobalLock", h)
	if q == 0 {
		call(k, "GlobalFree", h)
		return
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(q)), len(b)), b)
	call(k, "GlobalUnlock", h)
	if call(u, "SetClipboardData", 13, h) == 0 {
		call(k, "GlobalFree", h)
	}
}
func csvWrite(path string, rows [][]string) error {
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	defer f.Close()
	_, _ = f.Write([]byte{0xef, 0xbb, 0xbf})
	c := csv.NewWriter(f)
	for _, r := range rows {
		if e = c.Write(r); e != nil {
			return e
		}
	}
	c.Flush()
	return c.Error()
}
func csvSafe(s string) string {
	if strings.HasPrefix(s, "=") || strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "@") || strings.HasPrefix(s, "\t") || strings.HasPrefix(s, "\r") {
		return "'" + s
	}
	return s
}
func export() {
	if ai < 0 {
		return
	}
	f := pick(false, true, "CSV|*.csv|")
	if len(f) == 0 {
		return
	}
	rows := [][]string{{"path", "title", "caption", "tags", "schedule", "utc_offset", "status", "account"}}
	for _, i := range visible {
		v := state.Videos[i]
		rows = append(rows, []string{csvSafe(v.Path), csvSafe(v.Title), csvSafe(v.Caption), csvSafe(v.Tags), v.Schedule, state.Accounts[ai].Offset, v.Status, csvSafe(state.Accounts[ai].Name)})
	}
	if e := csvWrite(f[0], rows); e != nil {
		msg(e.Error())
	} else {
		status("CSV 已导出")
	}
}
func importCSV() {
	if ai < 0 {
		return
	}
	f := pick(false, false, "CSV|*.csv|")
	if len(f) == 0 {
		return
	}
	b, e := os.ReadFile(f[0])
	if e != nil {
		msg(e.Error())
		return
	}
	rows, e := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(b), "\ufeff"))).ReadAll()
	if e != nil || len(rows) < 2 {
		msg("CSV 格式错误或没有数据")
		return
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		idx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	if _, ok := idx["path"]; !ok {
		msg("需要 path,title,caption,tags 列；先导出模板")
		return
	}
	n := 0
	for _, r := range rows[1:] {
		for _, i := range visible {
			v := &state.Videos[i]
			if !strings.EqualFold(v.Path, r[idx["path"]]) {
				continue
			}
			for key, d := range map[string]*string{"title": &v.Title, "caption": &v.Caption, "tags": &v.Tags} {
				if j, ok := idx[key]; ok {
					*d = r[j]
				}
			}
			n++
		}
	}
	save()
	refreshVideos()
	msg(fmt.Sprintf("更新 %d 条文案（按完整路径匹配）", n))
}
func client(pr *url.URL) *http.Client {
	tr := &http.Transport{Proxy: nil, ForceAttemptHTTP2: true}
	if pr != nil {
		tr.Proxy = http.ProxyURL(pr)
	}
	return &http.Client{Transport: tr, Timeout: 25 * time.Second, CheckRedirect: func(r *http.Request, prev []*http.Request) error { return http.ErrUseLastResponse }}
}
func async(fn func() func()) {
	if busy {
		msg("正在进行网络请求")
		return
	}
	busy = true
	status("正在连接 TikTok …")
	go func() { f := fn(); tasks <- func() { busy = false; f() }; call(u, "PostMessageW", hwnd, 0x8001, 0, 0) }()
}
func testProxy() {
	if ai < 0 {
		msg("请先选择并保存账号")
		return
	}
	pr, e := accountProxy(state.Accounts[ai])
	if e != nil {
		msg(e.Error())
		return
	}
	async(func() func() {
		c := client(pr)
		defer c.CloseIdleConnections()
		t := time.Now()
		r, e := c.Get("https://open.tiktokapis.com/v2/user/info/?fields=open_id")
		if e != nil {
			return func() {
				status("连接失败：请检查代理、认证、DNS 或 TLS")
				msg("无法连接 TikTok API。未进行直连回退。")
			}
		}
		r.Body.Close()
		result := fmt.Sprintf("TikTok API 已响应：HTTP %d，%d ms（不代表账号已登录）", r.StatusCode, time.Since(t).Milliseconds())
		if r.StatusCode == 407 {
			result = "代理认证失败：HTTP 407"
		} else if r.StatusCode == 403 || r.StatusCode == 429 || r.StatusCode >= 500 {
			result = fmt.Sprintf("请求收到 HTTP %d；访问受限或服务异常，不代表连接可用", r.StatusCode)
		}
		return func() { status(result); msg(result) }
	})
}
func readVideos() {
	if ai < 0 {
		msg("请先选择账号")
		return
	}
	token := strings.TrimSpace(get(tokenEdit))
	if token == "" {
		msg("请输入官方授权服务签发的 access token（需 video.list scope）")
		return
	}
	pr, e := accountProxy(state.Accounts[ai])
	if e != nil {
		msg(e.Error())
		return
	}
	f := pick(false, true, "CSV|*.csv|")
	if len(f) == 0 {
		return
	}
	set(tokenEdit, "")
	async(func() func() {
		c := client(pr)
		defer c.CloseIdleConnections()
		rows := [][]string{{"id", "title", "description", "create_time_utc", "views", "likes", "comments", "shares", "share_url"}}
		cursor := int64(0)
		pages := 0
		for {
			body, _ := json.Marshal(map[string]any{"max_count": 20, "cursor": cursor})
			req, _ := http.NewRequest("POST", "https://open.tiktokapis.com/v2/video/list/?fields=id,title,video_description,create_time,view_count,like_count,comment_count,share_count,share_url", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, e := c.Do(req)
			if e != nil {
				return func() { msg("API 请求失败；检查代理及网络。未执行直连回退。") }
			}
			b, e := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
			resp.Body.Close()
			var d struct {
				Data struct {
					Videos []struct {
						ID, Title   string
						Description string `json:"video_description"`
						Created     int64  `json:"create_time"`
						Views       int64  `json:"view_count"`
						Likes       int64  `json:"like_count"`
						Comments    int64  `json:"comment_count"`
						Shares      int64  `json:"share_count"`
						URL         string `json:"share_url"`
					}
					Cursor int64
					More   bool `json:"has_more"`
				}
				Error struct{ Code string }
			}
			if e != nil || json.Unmarshal(b, &d) != nil || resp.StatusCode != 200 || (d.Error.Code != "" && d.Error.Code != "ok") {
				code := d.Error.Code
				return func() {
					msg(fmt.Sprintf("读取失败：HTTP %d / %s。检查授权权限及有效期。", resp.StatusCode, code))
				}
			}
			for _, v := range d.Data.Videos {
				rows = append(rows, []string{v.ID, csvSafe(v.Title), csvSafe(v.Description), time.Unix(v.Created, 0).UTC().Format(time.RFC3339), strconv.FormatInt(v.Views, 10), strconv.FormatInt(v.Likes, 10), strconv.FormatInt(v.Comments, 10), strconv.FormatInt(v.Shares, 10), csvSafe(v.URL)})
			}
			pages++
			if !d.Data.More || d.Data.Cursor == cursor || pages >= 50 {
				break
			}
			cursor = d.Data.Cursor
		}
		e := csvWrite(f[0], rows)
		return func() {
			if e != nil {
				msg("CSV 保存失败")
			} else {
				msg(fmt.Sprintf("已导出 %d 条公开作品（最多 50 页），来自所提供 token 的账号。", len(rows)-1))
				status("公开作品 CSV 已导出")
			}
		}
	})
}
func handle(id, notify int) {
	switch id {
	case accList:
		if notify == 1 {
			ai = int(send(accList, 0x188, 0, 0))
			loadAcc()
		}
	case videoList:
		if notify == 1 {
			selectOne()
		}
	case 110:
		saveAccount(true)
	case 111:
		saveAccount(false)
	case 112:
		if ai >= 0 && confirm("删除当前账号及本地视频任务？原始视频与浏览器资料不会删除。") {
			a := state.Accounts[ai].ID
			stopCore(a)
			vs := state.Videos[:0]
			for _, v := range state.Videos {
				if v.Account != a {
					vs = append(vs, v)
				}
			}
			state.Videos = vs
			state.Accounts = append(state.Accounts[:ai], state.Accounts[ai+1:]...)
			ai = -1
			save()
			refreshAcc()
		}
	case 113:
		testProxy()
	case 114:
		browserTarget(tiktokQR)
	case 117:
		browserTarget(tiktokStudio)
	case 118:
		browserTarget(tiktokQR)
	case 115:
		readVideos()
	case 116:
		showProxy()
	case 210:
		importVideos()
	case 211:
		send(videoList, 0x185, 1, ^uintptr(0))
	case 213:
		xs := chosen()
		if len(xs) == 1 {
			openFile(state.Videos[xs[0]].Path)
		} else {
			msg("请选择单个视频")
		}
	case 214:
		xs := chosen()
		if len(xs) == 1 {
			v := state.Videos[xs[0]]
			clip(strings.TrimSpace(v.Caption + " " + v.Tags))
			status("文案已复制")
		} else {
			msg("请选择单个视频")
		}
	case 215:
		export()
	case 216:
		importCSV()
	case 221:
		browserTarget(tiktokStudio + "/upload")
	case 212, 217, 218, 219, 220, 222, 223:
		xs := chosen()
		if len(xs) == 0 {
			msg("请先选择视频")
			return
		}
		switch id {
		case 212:
			if !confirm("删除所选本地任务？不会删除视频文件。") {
				return
			}
			del := map[int]bool{}
			for _, i := range xs {
				del[i] = true
			}
			vs := state.Videos[:0]
			for i, v := range state.Videos {
				if !del[i] {
					vs = append(vs, v)
				}
			}
			state.Videos = vs
		case 217, 218:
			if !confirm(fmt.Sprintf("更新所选 %d 个视频的文案？", len(xs))) {
				return
			}
			for _, i := range xs {
				v := &state.Videos[i]
				if id == 217 {
					v.Title = get(titleEdit)
					v.Caption = get(capEdit)
					v.Tags = get(tagsEdit)
				} else {
					v.Caption = strings.TrimSpace(v.Caption + "\n" + get(capEdit))
					v.Tags = strings.TrimSpace(v.Tags + " " + get(tagsEdit))
				}
			}
		case 219, 220, 223:
			if id != 223 && !confirm("请确认这些视频已在 TikTok 官方页面完成相应操作。此标记仅为本地记录。") {
				return
			}
			for _, i := range xs {
				v := &state.Videos[i]
				switch id {
				case 219:
					v.Status = "人工确认已提交"
				case 220:
					v.Status = "人工确认已发布"
				case 223:
					if v.Schedule == "" {
						v.Status = "待排期"
					} else {
						v.Status = "已排期·本地"
					}
				}
			}
		case 222:
			t, e := time.Parse("2006-01-02 15:04", get(dateEdit))
			n, e2 := strconv.Atoi(get(intervalEdit))
			if e != nil || e2 != nil || n < 1 || n > 10080 {
				msg("时间格式 YYYY-MM-DD HH:MM；间隔 1–10080 分钟")
				return
			}
			for _, i := range xs {
				v := state.Videos[i]
				if strings.HasPrefix(v.Status, "人工确认") {
					msg("选中任务含已提交/发布项，请先核对并重置状态")
					return
				}
			}
			for j, i := range xs {
				v := &state.Videos[i]
				v.Schedule = t.Add(time.Duration(j) * time.Duration(n) * time.Minute).Format("2006-01-02 15:04")
				v.Status = "已排期·本地"
			}
		}
		save()
		refreshVideos()
	}
}

type wc struct {
	Style                                           uint32
	Proc                                            uintptr
	ClsExtra, WndExtra                              int32
	Instance, Icon, Cursor, Background, Menu, Class uintptr
}
type message struct {
	Hwnd    uintptr
	Msg     uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

func proc(h, m, wp, lp uintptr) uintptr {
	if result, handled := themeMessage(h, m, wp, lp); handled {
		return result
	}
	switch m {
	case 0x0005: // WM_SIZE
		if matrixView != nil {
			if wp == 1 {
				_ = matrixView.Hide()
			} else {
				matrixView.Resize()
				_ = matrixView.Show()
			}
		}
	case 0x0018: // WM_SHOWWINDOW
		if matrixView != nil && wp != 0 {
			matrixView.Resize()
			_ = matrixView.Show()
		}
	case 0x0003: // WM_MOVE
		if matrixView != nil {
			_ = matrixView.NotifyParentWindowPositionChanged()
		}
	case 0x0007: // WM_SETFOCUS
		if matrixView != nil {
			matrixView.Focus()
		}
	case matrixProbeMessage:
		finishMatrixProbe()
		return 0
	case matrixMessage:
		dispatchMatrixRequest()
		return 0
	case matrixResultMessage:
		finishMatrixRewrite()
		return 0
	case 0x111:
		handle(int(wp&65535), int((wp>>16)&65535))
		return 0
	case 0x0006: // WM_ACTIVATE
		if wp&65535 != 0 {
			updateAccountSession()
		}
	case 0x8001:
		select {
		case f := <-tasks:
			f()
		default:
		}
		return 0
	case 2:
		for h := range qrWindows {
			call(u, "DestroyWindow", h)
		}
		stopAll()
		call(u, "PostQuitMessage", 0)
		return 0
	}
	return call(u, "DefWindowProcW", h, m, wp, lp)
}
func main() {
	runtime.LockOSThread()
	call(u, "SetProcessDPIAware")
	base, e := os.UserConfigDir()
	if e != nil {
		base = os.TempDir()
	}
	root = filepath.Join(base, "TikTokMatrix")
	if e = os.MkdirAll(root, 0700); e != nil {
		msg("无法建立数据目录")
		return
	}
	if b, e := os.ReadFile(filepath.Join(root, "data.json")); e == nil {
		if json.Unmarshal(b, &state) != nil {
			msg("本地数据文件无法解析，程序停止以防覆盖")
			return
		}
	} else if !os.IsNotExist(e) {
		msg("无法读取本地数据：" + e.Error())
		return
	}
	configureBundledMihomo()
	ins := call(k, "GetModuleHandleW", 0)
	cl := w("TikTokMatrixNative")
	c := wc{Proc: syscall.NewCallback(proc), Instance: ins, Cursor: call(u, "LoadCursorW", 0, 32512), Class: uintptr(unsafe.Pointer(cl))}
	call(u, "RegisterClassW", uintptr(unsafe.Pointer(&c)))
	hwnd = call(u, "CreateWindowExW", 0, uintptr(unsafe.Pointer(cl)), p("TikTok Matrix"), 0x02CF0000, 0x80000000, 0x80000000, 1220, 830, 0, 0, ins, 0)
	if hwnd == 0 {
		return
	}
	for i := range state.Accounts {
		if state.Accounts[i].Kind != "内容" {
			state.Accounts[i].Kind = "内容"
		}
	}
	if len(state.Accounts) > 0 {
		ai = 0
	}
	themeWindow(hwnd)
	sizeDarkWorkspace(hwnd)
	call(u, "ShowWindow", hwnd, 1)
	call(u, "UpdateWindow", hwnd)
	if err := openMatrixWorkspace(); err != nil {
		msg(err.Error() + "。已打开兼容模式。安装 WebView2 Runtime 后可使用完整工作台。")
		setupDarkWorkspace()
	}
	call(u, "ShowWindow", hwnd, 1)
	call(u, "UpdateWindow", hwnd)
	var m message
	for {
		r := int32(call(u, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0))
		if r <= 0 {
			break
		}
		dialog := hwnd
		if ph != 0 {
			dialog = ph
		}
		if (matrixView == nil || ph != 0) && call(u, "IsDialogMessageW", dialog, uintptr(unsafe.Pointer(&m))) != 0 {
			continue
		}
		call(u, "TranslateMessage", uintptr(unsafe.Pointer(&m)))
		call(u, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}
