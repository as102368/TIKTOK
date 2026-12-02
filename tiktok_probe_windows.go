package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const tiktokProbeURL = "https://www.tiktok.com/"
const maxProbeBytes = 512 * 1024

func matrixProxyHealthPath(name string) string {
	query := url.Values{"url": {tiktokProbeURL}, "timeout": {"10000"}}
	return "/proxies/" + url.PathEscape(name) + "/delay?" + query.Encode()
}

func prepareTikTokProbe(subID string, names []string) (*Core, error) {
	if len(names) == 0 || len(names) > proxyProbeLimit {
		return nil, fmt.Errorf("请选择 1 至 %d 个节点", proxyProbeLimit)
	}
	core, err := matrixOpenProxyPreview(subID)
	if err != nil {
		return nil, err
	}
	nodes, err := matrixProxyNodes(core)
	if err != nil {
		return nil, err
	}
	available := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		available[node.Name] = true
	}
	for _, name := range names {
		if !available[name] {
			return nil, errors.New("节点列表已变化，请重新加载")
		}
		delete(available, name)
	}
	return core, nil
}

func matrixProbeProxyNodes(subID string, names []string) ([]matrixProxyProbe, error) {
	core, err := prepareTikTokProbe(subID, names)
	if err != nil {
		return nil, err
	}
	return runTikTokProbes(core, names, nil), nil
}

func runTikTokProbes(core *Core, names []string, progress func(matrixProxyProbe)) []matrixProxyProbe {
	results := make([]matrixProxyProbe, 0, len(names))
	proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", core.port))
	for _, name := range names {
		result := matrixProxyProbe{Name: name}
		// This is the isolated preview core. Account proxy processes are unaffected.
		err := coreRequest(core, "PUT", "/proxies/ACCOUNT", map[string]string{"name": name}, nil)
		if err == nil {
			var selected struct{ Now string }
			err = coreRequest(core, "GET", "/proxies/ACCOUNT", nil, &selected)
			if err == nil && selected.Now != name {
				err = errors.New("节点切换校验失败")
			}
		}
		if err != nil {
			result.Error = "测速节点切换失败"
		} else {
			transport := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true, ForceAttemptHTTP2: true}
			c := &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(req *http.Request, prev []*http.Request) error {
				host := strings.ToLower(req.URL.Hostname())
				if req.URL.Scheme != "https" || (host != "tiktok.com" && !strings.HasSuffix(host, ".tiktok.com")) || len(prev) >= 5 {
					return errors.New("TikTok 重定向异常")
				}
				return nil
			}}
			result = measureTikTokResponse(c, name, tiktokProbeURL)
			c.CloseIdleConnections()
		}
		results = append(results, result)
		if progress != nil {
			progress(result)
		}
	}
	return results
}

func measureTikTokResponse(c *http.Client, name, target string) matrixProxyProbe {
	result := matrixProxyProbe{Name: name}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		result.Error = "测速请求无效"
		return result
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 TikTokMatrix/4.0")
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("Cache-Control", "no-cache")
	started := time.Now()
	resp, err := c.Do(req)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.Error = "连接 TikTok 超时"
		} else {
			result.Error = "无法通过此节点连接 TikTok（连接、DNS 或 TLS 失败）"
		}
		return result
	}
	defer resp.Body.Close()
	result.Delay = max(1, int(time.Since(started).Milliseconds()))
	result.HTTPStatus = resp.StatusCode
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		result.Error = fmt.Sprintf("TikTok 返回 HTTP %d", resp.StatusCode)
		return result
	}
	bodyStart := time.Now()
	result.Bytes, err = io.Copy(io.Discard, io.LimitReader(resp.Body, maxProbeBytes))
	if err != nil {
		result.Error = "TikTok 响应读取中断"
		return result
	}
	if result.Bytes == 0 {
		result.Error = "TikTok 返回空响应"
		return result
	}
	result.Speed = float64(result.Bytes) / 1048576 / time.Since(bodyStart).Seconds()
	return result
}

const matrixProbeMessage = 0x8004

var matrixProbing bool
var matrixProbeEvents = make(chan tikTokProbeEvent, 20)

type tikTokProbeEvent struct {
	ID      int
	SubID   string
	Probe   *matrixProxyProbe
	Results []matrixProxyProbe
	Done    bool
}

func beginMatrixProbe(req matrixRPC) {
	if matrixProbing {
		replyMatrix(matrixView, req.ID, nil, errors.New("正在测试 TikTok 节点，请稍候"))
		return
	}
	var args matrixProxyArgs
	if err := json.Unmarshal(req.Payload, &args); err != nil {
		replyMatrix(matrixView, req.ID, nil, errors.New("测速参数无效"))
		return
	}
	core, err := prepareTikTokProbe(args.ID, args.Names)
	if err != nil {
		replyMatrix(matrixView, req.ID, nil, err)
		return
	}
	matrixProbing = true
	window := hwnd
	go func() {
		results := runTikTokProbes(core, args.Names, func(probe matrixProxyProbe) {
			matrixProbeEvents <- tikTokProbeEvent{ID: req.ID, SubID: args.ID, Probe: &probe}
			call(u, "PostMessageW", window, matrixProbeMessage, 0, 0)
		})
		matrixProbeEvents <- tikTokProbeEvent{ID: req.ID, SubID: args.ID, Results: results, Done: true}
		call(u, "PostMessageW", window, matrixProbeMessage, 0, 0)
	}()
}
func finishMatrixProbe() {
	for {
		select {
		case event := <-matrixProbeEvents:
			if event.Done {
				matrixProbing = false
				replyMatrix(matrixView, event.ID, event.Results, nil)
			} else {
				payload, _ := json.Marshal(map[string]any{"subID": event.SubID, "probe": event.Probe})
				matrixView.Eval("window.dispatchEvent(new CustomEvent('matrix-probe-progress',{detail:" + string(payload) + "}))")
			}
		default:
			return
		}
	}
}
