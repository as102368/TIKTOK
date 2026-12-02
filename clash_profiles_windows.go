// SPDX-License-Identifier: GPL-3.0-or-later
// Profile mapping and app-owned control-plane handling adapted from Clash Verge Rev.
// Upstream 623f5681167fa239d048315437efd8f6c5351837, prfitem.rs and enhance/mod.rs.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

func validateMihomoPath(path string) error {
	name := strings.ToLower(filepath.Base(path))
	if name == "tiktokmatrix.exe" || name == "tiktokmatrix_v2.exe" || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return errors.New("请选择真正的 Mihomo 内核，不能选择 TikTokMatrix 主程序")
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		return errors.New("Mihomo 内核文件不存在")
	}
	return nil
}

func verifyMihomo(path string) error {
	if err := validateMihomoPath(path); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-v")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	output, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(strings.ToLower(string(output)), "mihomo") {
		return errors.New("所选文件未返回 Mihomo 版本信息，请选择 bin 目录中的官方 Mihomo 内核")
	}
	return nil
}

func configureBundledMihomo() {
	if state.CorePath != "" && validateMihomoPath(state.CorePath) == nil {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	paths, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "bin", "mihomo*.exe"))
	for _, path := range paths {
		if verifyMihomo(path) == nil {
			state.CorePath = path
			_ = saveMatrix()
			return
		}
	}
}

func clashRuntimeConfig(payload string, port, api int, secret string) (map[string]any, error) {
	// Clash Verge parses a remote profile as a YAML Mapping, then enforces app-owned keys.
	var profile map[string]any
	if err := yaml.Unmarshal([]byte(payload), &profile); err != nil || profile == nil {
		return nil, errors.New("订阅不是有效的 Clash YAML 配置，请获取 Clash/Mihomo 格式的订阅链接")
	}
	proxies, hasProxies := profile["proxies"].([]any)
	providers, hasProviders := profile["proxy-providers"].(map[string]any)
	if (!hasProxies || len(proxies) == 0) && (!hasProviders || len(providers) == 0) {
		return nil, errors.New("订阅缺少 proxies 或 proxy-providers 节点，请切换到 Clash/Mihomo 订阅格式")
	}
	names := []string{}
	for _, node := range proxies {
		item, ok := node.(map[string]any)
		if !ok {
			return nil, errors.New("订阅节点格式错误")
		}
		name, _ := item["name"].(string)
		if name == "" || name == "ACCOUNT" || matrixProxyReserved(strings.ToUpper(name)) {
			return nil, errors.New("订阅包含无效或保留的节点名称")
		}
		names = append(names, name)
	}
	uses := []string{}
	for name, raw := range providers {
		provider, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("订阅 provider 格式错误")
		}
		if provider["type"] != "http" {
			return nil, errors.New("远程订阅中的 provider 需要 HTTP 类型，文件 provider 请使用包含实际节点的订阅")
		}
		// Keep provider cache inside the account working directory.
		provider["path"] = "./providers/" + uid() + ".yaml"
		uses = append(uses, name)
	}
	if len(names) == 0 {
		names = append(names, "REJECT")
	}
	group := map[string]any{"name": "ACCOUNT", "type": "select", "proxies": names}
	if len(uses) > 0 {
		group["use"] = uses
	}
	cfg := map[string]any{"mixed-port": port, "allow-lan": false, "bind-address": "127.0.0.1", "external-controller": fmt.Sprintf("127.0.0.1:%d", api), "secret": secret, "mode": "rule", "log-level": "warning", "ipv6": false, "profile": map[string]any{"store-selected": false}, "proxy-groups": []any{group}, "rules": []string{"MATCH,ACCOUNT"}}
	// Retain subscription rule groups, DNS, sniffer and rule providers for rule mode.
	for _, key := range []string{"dns", "hosts", "sniffer", "rule-providers", "sub-rules", "geodata-mode", "geox-url", "geo-auto-update", "geo-update-interval", "find-process-mode", "global-client-fingerprint"} {
		if value, ok := profile[key]; ok {
			cfg[key] = value
		}
	}
	if groups, ok := profile["proxy-groups"].([]any); ok {
		for _, raw := range groups {
			node, ok := raw.(map[string]any)
			if !ok {
				return nil, errors.New("订阅策略组格式错误")
			}
			if node["name"] == "ACCOUNT" {
				return nil, errors.New("订阅策略组名称 ACCOUNT 与账号选择器冲突")
			}
		}
		cfg["proxy-groups"] = append(groups, group)
	}
	if rules, ok := profile["rules"].([]any); ok && len(rules) > 0 {
		cfg["rules"] = rules
	}
	if providers, ok := profile["rule-providers"].(map[string]any); ok {
		for _, raw := range providers {
			item, ok := raw.(map[string]any)
			if !ok {
				return nil, errors.New("规则集合格式错误")
			}
			if item["type"] == "http" {
				item["path"] = "./rules/" + uid() + ".yaml"
			}
		}
	}
	cfg["mode"] = effectiveProxyMode()
	if len(proxies) > 0 {
		cfg["proxies"] = proxies
	}
	if len(providers) > 0 {
		cfg["proxy-providers"] = providers
	}
	return cfg, nil
}

func validateClashConfig(exe, dir, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-t", "-d", dir, "-f", file)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	output, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if len(detail) > 1800 {
			detail = detail[len(detail)-1800:]
		}
		if ctx.Err() != nil {
			return errors.New("Mihomo 配置校验超时，请检查 provider 下载连接")
		}
		return fmt.Errorf("Mihomo 配置校验失败：%s", detail)
	}
	return nil
}

// Adapted from PrfItem::fix_dirty_url in the bundled Clash Verge Rev source.
func normalizeClashSubscriptionURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.Scheme != "https" || u.User != nil {
		return nil, errors.New("请输入 HTTPS 订阅链接")
	}
	if u.RawQuery == "" && strings.Contains(u.Path, "&") {
		path, query, _ := strings.Cut(u.Path, "&")
		values, err := url.ParseQuery(query)
		if err != nil {
			return nil, errors.New("订阅链接参数格式错误")
		}
		u.Path = path
		u.RawPath = ""
		u.RawQuery = values.Encode()
	}
	return u, nil
}

func prepareGeoData(dir string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	resources := filepath.Join(filepath.Dir(executable), "ClashVerge", "resources")
	if _, err := os.Stat(resources); os.IsNotExist(err) {
		wd, _ := os.Getwd()
		resources = filepath.Join(wd, "ClashVerge", "resources")
	}
	for _, name := range []string{"Country.mmdb", "ASN.mmdb", "geoip.dat", "geosite.dat"} {
		source := filepath.Join(resources, name)
		if _, err := os.Stat(source); os.IsNotExist(err) {
			continue
		}
		destination := filepath.Join(dir, name)
		if err := os.Link(source, destination); err == nil {
			continue
		}
		input, err := os.Open(source)
		if err != nil {
			return err
		}
		output, err := os.Create(destination)
		if err != nil {
			input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		err = errors.Join(copyErr, input.Close(), output.Close())
		if err != nil {
			return err
		}
	}
	return nil
}
