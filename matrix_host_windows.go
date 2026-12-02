package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"
)

//go:embed web/index.html web/*.css web/*.js
var matrixAssets embed.FS

const (
	matrixMessage       = 0x8002
	matrixResultMessage = 0x8003
)

type matrixRPC struct {
	ID         int             `json:"id"`
	Capability string          `json:"capability"`
	Action     string          `json:"action"`
	Payload    json.RawMessage `json:"payload"`
}

var matrixView *edge.Chromium
var matrixRequests []matrixRPC
var matrixFiles sync.Map
var matrixMediaURL string
var matrixRewriting bool

type matrixRPCResult struct {
	ID    int
	Value any
	Err   error
}

var matrixRewriteResult = make(chan matrixRPCResult, 1)

func matrixPage(capability, mediaOrigin string) (string, error) {
	page, err := matrixAssets.ReadFile("web/index.html")
	if err != nil {
		return "", err
	}
	var styles, scripts strings.Builder
	css, _ := fs.Glob(matrixAssets, "web/*.css")
	for _, name := range css {
		contents, err := matrixAssets.ReadFile(name)
		if err != nil {
			return "", err
		}
		styles.Write(contents)
		styles.WriteByte('\n')
	}
	js, _ := fs.Glob(matrixAssets, "web/*.js")
	for _, name := range js {
		contents, err := matrixAssets.ReadFile(name)
		if err != nil {
			return "", err
		}
		scripts.WriteString(`<script nonce="` + capability + `">`)
		scripts.Write(contents)
		scripts.WriteString("\n</script>\n")
	}
	if mediaOrigin == "" {
		mediaOrigin = "'none'"
	}
	return strings.NewReplacer("MATRIX_CAPABILITY", capability, "MATRIX_MEDIA_ORIGIN", mediaOrigin,
		"<!-- MATRIX_CSS -->", styles.String(), "<!-- MATRIX_JS -->", scripts.String()).Replace(string(page)), nil
}

func openMatrixWorkspace() error {
	if version, err := webviewloader.GetInstalledVersion(); err != nil || version == "" {
		return errors.New("找不到 Microsoft Edge WebView2 Runtime")
	}
	capability := uid() + uid()
	mediaOrigin := startMatrixMedia(capability)
	page, err := matrixPage(capability, mediaOrigin)
	if err != nil {
		return err
	}
	view := edge.NewChromium()
	view.DataPath = filepath.Join(root, "matrix-ui")
	view.SetGlobalPermission(edge.CoreWebView2PermissionStateDeny)
	view.MessageCallback = func(message string) {
		var req matrixRPC
		if len(message) > 1<<20 || json.Unmarshal([]byte(message), &req) != nil || req.ID < 1 ||
			subtle.ConstantTimeCompare([]byte(capability), []byte(req.Capability)) != 1 {
			return
		}
		if len(matrixRequests) >= 32 {
			replyMatrix(view, req.ID, nil, errors.New("等待当前操作完成后重试"))
			return
		}
		matrixRequests = append(matrixRequests, req)
		call(u, "PostMessageW", hwnd, matrixMessage, 0, 0)
	}
	if !embedMatrixView(view) {
		return errors.New("WebView2 无法初始化")
	}
	settings, err := view.GetSettings()
	if err != nil {
		return err
	}
	_ = settings.PutAreDefaultContextMenusEnabled(false)
	_ = settings.PutAreDevToolsEnabled(false)
	_ = settings.PutIsStatusBarEnabled(false)
	_ = settings.PutAreHostObjectsAllowed(false)
	view.WebResourceRequestedCallback = func(request *edge.ICoreWebView2WebResourceRequest, args *edge.ICoreWebView2WebResourceRequestedEventArgs) {
		uri, _ := request.GetUri()
		if matrixMediaURL != "" && strings.HasPrefix(uri, matrixMediaURL) {
			return
		}
		blocked, err := view.Environment().CreateWebResourceResponse(nil, 403, "Forbidden", "Content-Type: text/plain")
		if err == nil {
			_ = args.PutResponse(blocked)
		}
	}
	view.AddWebResourceRequestedFilter("http*", edge.COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL)
	matrixView = view
	themeWindow(hwnd)
	sizeDarkWorkspace(hwnd)
	view.Resize()
	if err := view.Show(); err != nil {
		matrixView = nil
		return errors.New("无法显示 WebView2 工作台")
	}
	view.NavigateToString(page)
	return nil
}

func embedMatrixView(view *edge.Chromium) (ok bool) {
	defer func() {
		// A failed upstream COM controller callback can pass a nil pointer.
		if recover() != nil {
			ok = false
		}
	}()
	return view.Embed(hwnd) && view.GetController() != nil
}

var matrixActionRunning bool

func dispatchMatrixRequest() {
	if len(matrixRequests) == 0 || matrixActionRunning || matrixView == nil {
		return
	}
	matrixActionRunning = true
	req := matrixRequests[0]
	matrixRequests[0] = matrixRPC{}
	matrixRequests = matrixRequests[1:]
	if matrixProbing && strings.HasPrefix(req.Action, "proxy.") && req.Action != "proxy.status" {
		replyMatrix(matrixView, req.ID, nil, errors.New("请等待 TikTok 测速完成后再修改代理"))
	} else if req.Action == "proxy.test" {
		beginMatrixProbe(req)
	} else if req.Action == "publish.rewrite" {
		beginMatrixRewrite(req)
	} else {
		value, err := matrixAction(req.Action, req.Payload)
		replyMatrix(matrixView, req.ID, value, err)
	}
	matrixActionRunning = false
	if len(matrixRequests) > 0 {
		call(u, "PostMessageW", hwnd, matrixMessage, 0, 0)
	}
}

func beginMatrixRewrite(req matrixRPC) {
	if matrixRewriting {
		replyMatrix(matrixView, req.ID, nil, errors.New("正在改写文案，请等待当前请求完成"))
		return
	}
	matrixRewriting = true
	window := hwnd
	go func() {
		// This action only calls the text API. It does not mutate application state.
		value, err := publishingAction(req.Action, req.Payload)
		matrixRewriteResult <- matrixRPCResult{req.ID, value, err}
		call(u, "PostMessageW", window, matrixResultMessage, 0, 0)
	}()
}

func finishMatrixRewrite() {
	select {
	case result := <-matrixRewriteResult:
		matrixRewriting = false
		if matrixView != nil {
			replyMatrix(matrixView, result.ID, result.Value, result.Err)
		}
	default:
	}
}

func replyMatrix(view *edge.Chromium, id int, value any, err error) {
	var reason string
	if err != nil {
		reason = err.Error()
	}
	payload, err := json.Marshal([]any{id, value, reason})
	if err != nil {
		return
	}
	view.Eval("window.__matrixReply?.(..." + string(payload) + ")")
}

func startMatrixMedia(capability string) string {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return ""
	}
	host := listener.Addr().String()
	pathPrefix := "/preview/" + capability + "/"
	origin := "http://" + host
	matrixMediaURL = origin + pathPrefix
	server := &http.Server{
		ReadHeaderTimeout: 3 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method != http.MethodGet && r.Method != http.MethodHead) || r.Host != host || !strings.HasPrefix(r.URL.Path, pathPrefix) {
				http.NotFound(w, r)
				return
			}
			savedPath, ok := matrixFiles.Load(strings.TrimPrefix(r.URL.Path, pathPrefix))
			if !ok {
				http.NotFound(w, r)
				return
			}
			file, err := os.Open(savedPath.(string))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer file.Close()
			info, err := file.Stat()
			if err != nil || !info.Mode().IsRegular() {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", matrixVideoType(info.Name()))
			http.ServeContent(w, r, info.Name(), info.ModTime(), file)
		}),
	}
	go func() { _ = server.Serve(listener) }()
	return origin
}

func matrixVideoType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	case ".mkv":
		return "video/x-matroska"
	}
	return ""
}

func registerMatrixMedia(videos []Video) {
	if matrixMediaURL == "" {
		return
	}
	active := make(map[string]bool, len(videos))
	for _, v := range videos {
		if filepath.IsAbs(v.Path) && matrixVideoType(v.Path) != "" {
			active[v.ID] = true
			matrixFiles.Store(v.ID, v.Path)
		}
	}
	matrixFiles.Range(func(key, _ any) bool {
		if !active[key.(string)] {
			matrixFiles.Delete(key)
		}
		return true
	})
}
