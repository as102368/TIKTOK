package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
)

func effectiveProxyMode() string {
	switch state.ProxyMode {
	case "global", "direct":
		return state.ProxyMode
	default:
		return "rule"
	}
}
func applyProxyMode(core *Core, mode string) error {
	if mode == "global" {
		if err := coreRequest(core, "PUT", "/proxies/GLOBAL", map[string]string{"name": "ACCOUNT"}, nil); err != nil {
			return err
		}
	}
	return coreRequest(core, "PATCH", "/configs", map[string]string{"mode": mode}, nil)
}
func setProxyMode(mode string) error {
	if mode != "global" && mode != "rule" && mode != "direct" {
		return errors.New("请选择全局代理、规则代理或直连模式")
	}
	previous := effectiveProxyMode()
	changed := []*Core{}
	rollback := func() {
		for _, core := range changed {
			_ = applyProxyMode(core, previous)
		}
	}
	for _, core := range cores {
		if !coreAlive(core) {
			continue
		}
		if err := applyProxyMode(core, mode); err != nil {
			rollback()
			return err
		}
		changed = append(changed, core)
	}
	previousStored := state.ProxyMode
	state.ProxyMode = mode
	if err := saveMatrix(); err != nil {
		state.ProxyMode = previousStored
		rollback()
		return err
	}
	return nil
}
func fullClashPath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "ClashVerge", "clash-verge.exe")
}
func fullClashAvailable() bool {
	path := fullClashPath()
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
func openFullClash() error {
	if !fullClashAvailable() {
		return errors.New("项目目录缺少官方 Clash Verge 完整客户端")
	}
	path := fullClashPath()
	cmd := exec.Command(path)
	cmd.Dir = filepath.Dir(path)
	if err := cmd.Start(); err != nil {
		return errors.New("无法打开 Clash Verge 完整客户端")
	}
	go cmd.Wait()
	return nil
}
