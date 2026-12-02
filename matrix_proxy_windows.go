package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"time"
)

const (
	matrixPreviewCore  = "matrix-preview"
	matrixValidateCore = "matrix-validate"
	proxyProbeLimit    = 16
)

type matrixProxyNode struct {
	Name string
	Type string
}

type matrixProxyProbe struct {
	Name       string
	Delay      int
	Speed      float64
	Bytes      int64
	HTTPStatus int
	Error      string
}

type matrixProxyArgs struct {
	ID         string
	Name       string
	URL        string
	Node       string
	Mode       string
	Names      []string
	AccountIDs []string
}

func matrixProxyAction(action string, payload json.RawMessage) (any, error) {
	var args matrixProxyArgs
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &args); err != nil {
			return nil, errors.New("代理操作参数无效")
		}
	}
	switch action {
	case "proxy.mode":
		return nil, setProxyMode(args.Mode)
	case "proxy.full":
		return nil, openFullClash()
	case "proxy.status":
		return matrixProxyStatus(), nil
	case "proxy.core":
		return matrixChooseProxyCore()
	case "proxy.save":
		return matrixSaveSubscription(args)
	case "proxy.delete":
		return nil, matrixDeleteSubscription(args.ID)
	case "proxy.nodes":
		core, err := matrixOpenProxyPreview(args.ID)
		if err != nil {
			return nil, err
		}
		return matrixProxyNodes(core)
	case "proxy.test":
		return matrixProbeProxyNodes(args.ID, args.Names)
	case "proxy.bind", "proxy.unbind":
		return nil, matrixBindProxyNodes(args, action == "proxy.unbind")
	case "proxy.connect":
		return matrixCheckProxyAccount(args.ID)
	default:
		return nil, errors.New("未知代理操作")
	}
}

func matrixProxyStatus() any {
	type accountCore struct {
		ID      string
		Running bool
		Stale   bool
	}
	accounts := make([]accountCore, 0, len(state.Accounts))
	for _, account := range state.Accounts {
		core := cores[account.ID]
		if !coreAlive(core) {
			continue
		}
		sub := findSub(account.SubID)
		stale := sub == nil || core.sub != account.SubID || core.revision != sub.Updated || core.selected != account.Node
		accounts = append(accounts, accountCore{ID: account.ID, Running: !stale, Stale: stale})
	}
	info, err := os.Stat(state.CorePath)
	return struct {
		Configured bool
		Executable string
		Available  bool
		Accounts   []accountCore
	}{state.CorePath != "", state.CorePath, err == nil && !info.IsDir(), accounts}
}

func matrixChooseProxyCore() (bool, error) {
	files := pick(false, false, "Mihomo 可执行文件|*.exe|")
	if len(files) == 0 {
		return false, nil
	}
	if !strings.EqualFold(filepath.Ext(files[0]), ".exe") {
		return false, errors.New("请选择 Windows Mihomo 可执行文件")
	}
	if info, err := os.Stat(files[0]); err != nil || info.IsDir() {
		return false, errors.New("所选 Mihomo 文件不可用")
	}
	if err := verifyMihomo(files[0]); err != nil {
		return false, err
	}
	if strings.EqualFold(state.CorePath, files[0]) {
		return false, nil
	}
	for _, account := range state.Accounts {
		if account.SubID != "" {
			if err := matrixRequireClosedProfile(account); err != nil {
				return false, err
			}
		}
	}
	previous := state.CorePath
	state.CorePath = files[0]
	if err := saveMatrix(); err != nil {
		state.CorePath = previous
		return false, err
	}
	stopAll()
	return true, nil
}

func matrixSaveSubscription(args matrixProxyArgs) (any, error) {
	name, raw := strings.TrimSpace(args.Name), strings.TrimSpace(args.URL)
	if name == "" {
		return nil, errors.New("请填写订阅名称")
	}
	var previous *Subscription
	if args.ID != "" {
		previous = findSub(args.ID)
		if previous == nil {
			return nil, errors.New("订阅不存在")
		}
		if raw == "" {
			var err error
			raw, err = protect(previous.URLProtected, true)
			if err != nil {
				return nil, errors.New("原订阅链接无法解密，请重新输入")
			}
		}
		for _, account := range state.Accounts {
			if account.SubID == previous.ID {
				if err := matrixRequireClosedProfile(account); err != nil {
					return nil, err
				}
			}
		}
	}
	if state.CorePath == "" {
		return nil, errors.New("请先选择官方 Mihomo Windows 可执行文件")
	}
	if info, err := os.Stat(state.CorePath); err != nil || info.IsDir() || !strings.EqualFold(filepath.Ext(state.CorePath), ".exe") {
		return nil, errors.New("Mihomo 内核文件不可用，请重新选择已解压的 Windows Mihomo .exe")
	}
	data, err := getSubscription(raw)
	if err != nil {
		return nil, err
	}
	sealedURL, err := protect(raw, false)
	if err != nil {
		return nil, err
	}
	sealedPayload, err := protect(data, false)
	if err != nil {
		return nil, err
	}
	candidate := Subscription{ID: uid(), Name: name, URLProtected: sealedURL, PayloadProtected: sealedPayload, Updated: time.Now().Format("2006-01-02 15:04:05") + "/" + uid()[:6]}
	if previous != nil {
		candidate.ID = previous.ID
	}
	core, err := startCore(matrixValidateCore, &candidate)
	if err != nil {
		return nil, err
	}
	defer stopCore(matrixValidateCore)
	nodes, err := matrixProxyNodes(core)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		for _, account := range state.Accounts {
			if account.SubID == previous.ID && !slices.ContainsFunc(nodes, func(node matrixProxyNode) bool { return node.Name == account.Node }) {
				return nil, fmt.Errorf("新订阅缺少「%s」所用节点「%s」。请先调整该账号的绑定", account.Name, account.Node)
			}
		}
	}
	before := slices.Clone(state.Subscriptions)
	if previous == nil {
		state.Subscriptions = append(state.Subscriptions, candidate)
	} else {
		*previous = candidate
	}
	if err := saveMatrix(); err != nil {
		state.Subscriptions = before
		return nil, err
	}
	for _, account := range state.Accounts {
		if account.SubID == candidate.ID {
			stopCore(account.ID)
		}
	}
	if preview := cores[matrixPreviewCore]; preview != nil && preview.sub == candidate.ID {
		stopCore(matrixPreviewCore)
	}
	return struct {
		ID    string
		Nodes []matrixProxyNode
	}{candidate.ID, nodes}, nil
}

func matrixDeleteSubscription(id string) error {
	index := slices.IndexFunc(state.Subscriptions, func(sub Subscription) bool { return sub.ID == id })
	if index < 0 {
		return errors.New("订阅不存在")
	}
	for _, account := range state.Accounts {
		if account.SubID == id {
			return fmt.Errorf("「%s」仍在使用此订阅，请先解除或修改绑定", account.Name)
		}
	}
	before := slices.Clone(state.Subscriptions)
	state.Subscriptions = slices.Delete(state.Subscriptions, index, index+1)
	if err := saveMatrix(); err != nil {
		state.Subscriptions = before
		return err
	}
	if preview := cores[matrixPreviewCore]; preview != nil && preview.sub == id {
		stopCore(matrixPreviewCore)
	}
	return nil
}

func matrixOpenProxyPreview(id string) (*Core, error) {
	sub := findSub(id)
	if sub == nil {
		return nil, errors.New("请先选择订阅")
	}
	return startCore(matrixPreviewCore, sub)
}

func matrixProxyNodes(core *Core) ([]matrixProxyNode, error) {
	var provider struct{ Proxies []matrixProxyNode }
	if err := coreRequest(core, http.MethodGet, "/providers/proxies/subscription", nil, &provider); err != nil {
		var group struct{ All []string }
		if err := coreRequest(core, http.MethodGet, "/proxies/ACCOUNT", nil, &group); err != nil {
			return nil, err
		}
		for _, name := range group.All {
			if matrixProxyReserved(strings.ToUpper(name)) {
				continue
			}
			var node matrixProxyNode
			if err := coreRequest(core, http.MethodGet, "/proxies/"+url.PathEscape(name), nil, &node); err != nil {
				return nil, err
			}
			provider.Proxies = append(provider.Proxies, node)
		}
	}
	seen := make(map[string]bool)
	result := make([]matrixProxyNode, 0, len(provider.Proxies))
	for _, node := range provider.Proxies {
		name := strings.ToUpper(strings.TrimSpace(node.Name))
		kind := strings.ToUpper(strings.TrimSpace(node.Type))
		if name == "" || kind == "" || seen[node.Name] || matrixProxyReserved(name) || matrixProxyReserved(kind) {
			continue
		}
		seen[node.Name] = true
		result = append(result, node)
	}
	if len(result) == 0 {
		return nil, errors.New("订阅没有可绑定的兼容节点")
	}
	return result, nil
}

func matrixProxyReserved(value string) bool {
	switch value {
	case "DIRECT", "REJECT", "REJECTDROP", "REJECT-DROP", "PASS", "COMPATIBLE", "ACCOUNT", "SELECTOR", "URLTEST", "FALLBACK", "LOADBALANCE", "RELAY":
		return true
	}
	return false
}

func matrixRequireClosedProfile(account Account) error {
	for _, window := range qrWindows {
		if window.account == account.ID {
			return errors.New("请先关闭此账号的 TikTok 扫码或后台窗口")
		}
	}
	profile, err := accountProfile(root, account.ID)
	if err != nil {
		return fmt.Errorf("无法检查「%s」的浏览器资料", account.Name)
	}
	if pending := accountBrowsers[profile]; pending != nil {
		select {
		case <-pending:
		default:
			return fmt.Errorf("请先关闭「%s」的独立浏览器窗口", account.Name)
		}
	}
	running, err := browserProfileInUse(profile)
	if err != nil {
		return fmt.Errorf("无法确认「%s」的浏览器状态", account.Name)
	}
	if running {
		return fmt.Errorf("请先关闭「%s」的独立浏览器窗口", account.Name)
	}
	return nil
}

func matrixBindProxyNodes(args matrixProxyArgs, unbind bool) error {
	if len(args.AccountIDs) == 0 || len(args.AccountIDs) > len(state.Accounts) {
		return errors.New("请至少选择一个账号")
	}
	selected := make([]*Account, 0, len(args.AccountIDs))
	seen := make(map[string]bool, len(args.AccountIDs))
	for _, id := range args.AccountIDs {
		account := findAccount(id)
		if account == nil || seen[id] {
			return errors.New("账号不存在或重复")
		}
		seen[id] = true
		if unbind && account.SubID == "" || !unbind && account.SubID == args.ID && account.Node == args.Node {
			continue
		}
		if err := matrixRequireClosedProfile(*account); err != nil {
			return err
		}
		selected = append(selected, account)
	}
	if len(selected) == 0 {
		return nil
	}
	if !unbind {
		core, err := matrixOpenProxyPreview(args.ID)
		if err != nil {
			return err
		}
		nodes, err := matrixProxyNodes(core)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(nodes, func(node matrixProxyNode) bool { return node.Name == args.Node }) {
			return errors.New("所选节点不可绑定，请重新加载")
		}
		if err := selectNode(core, args.Node); err != nil {
			return err
		}
	}
	before := slices.Clone(state.Accounts)
	for _, account := range selected {
		account.SubID, account.Node = args.ID, args.Node
		if unbind {
			account.SubID, account.Node = "", ""
		}
	}
	if err := saveMatrix(); err != nil {
		state.Accounts = before
		return err
	}
	for _, account := range selected {
		stopCore(account.ID)
	}
	return nil
}

func matrixCheckProxyAccount(id string) (any, error) {
	account := findAccount(id)
	if account == nil {
		return nil, errors.New("请先选择账号")
	}
	if account.SubID != "" {
		core := cores[account.ID]
		sub := findSub(account.SubID)
		if !coreAlive(core) || sub == nil || core.sub != sub.ID || core.revision != sub.Updated || core.selected != account.Node {
			if err := matrixRequireClosedProfile(*account); err != nil {
				return nil, err
			}
		}
	}
	result, err := matrixCheckNetwork(*account)
	if err != nil {
		return nil, err
	}
	return struct {
		Code, Delay int
		Proxy       bool
	}{result.Status, result.Delay, account.SubID != "" || account.ProxyEncrypted != ""}, nil
}
