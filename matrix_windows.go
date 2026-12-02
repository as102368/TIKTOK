package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type MatrixSettings struct {
	ReviewDays int
}

type MatrixAnalytics struct {
	Owner, SyncedAt string
	Videos          []MatrixWork
	Truncated       bool
}

type MatrixWork struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Created int64  `json:"create_time"`
	Views   int64  `json:"view_count"`
	Likes   int64  `json:"like_count"`
	Replies int64  `json:"comment_count"`
	Shares  int64  `json:"share_count"`
	URL     string `json:"share_url"`
}

type matrixAccount struct {
	ID, Name, Offset, Kind, SubID, Node             string
	Username, UID, Region, QRAt, SessionConfirmedAt string
	HasProfile, HasManualProxy                      bool
	Avatar, LoginVerifiedAt                         string
	Followers, Following, Likes, Works              int64
	StatsRead                                       bool
}

type matrixNetwork struct {
	Account, CheckedAt string
	Status, Delay      int
}

var lastNetwork matrixNetwork

func saveMatrix() error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(root, "data-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(root, "data.json"))
}

func matrixSnapshot() any {
	accounts := make([]matrixAccount, 0, len(state.Accounts))
	for _, a := range state.Accounts {
		accounts = append(accounts, matrixAccount{
			ID: a.ID, Name: a.Name, Offset: a.Offset, Kind: a.Kind, SubID: a.SubID, Node: a.Node,
			Username: a.Username, UID: a.UID, Region: a.Region, QRAt: a.QRAt, SessionConfirmedAt: a.SessionConfirmedAt,
			StatsRead: a.StatsRead, Avatar: a.Avatar, LoginVerifiedAt: a.LoginVerifiedAt, Followers: a.Followers, Following: a.Following, Likes: a.Likes, Works: a.Works, HasProfile: matrixHasProfile(a.ID), HasManualProxy: a.ProxyEncrypted != "",
		})
	}
	type publicSubscription struct{ ID, Name, Updated, URL string }
	subscriptions := make([]publicSubscription, 0, len(state.Subscriptions))
	for _, s := range state.Subscriptions {
		rawURL, _ := protect(s.URLProtected, true)
		subscriptions = append(subscriptions, publicSubscription{s.ID, s.Name, s.Updated, rawURL})
	}
	analytics := make(map[string]MatrixAnalytics, len(state.Analytics))
	for id, entry := range state.Analytics {
		entry.Owner = ""
		analytics[id] = entry
	}
	registerMatrixMedia(state.Videos)
	return map[string]any{
		"accounts": accounts, "subscriptions": subscriptions, "videos": state.Videos, "library": state.Library, "libraryImports": state.LibraryImports,
		"analytics": analytics, "settings": state.Settings, "network": lastNetwork,
		"proxyMode": effectiveProxyMode(), "fullClashAvailable": fullClashAvailable(), "coreConfigured": state.CorePath != "", "mediaBase": matrixMediaURL,
	}
}

func matrixHasProfile(id string) bool {
	if _, err := os.Stat(filepath.Join(root, "qr-profiles", id, "EBWebView", "Default", "Preferences")); err == nil {
		return true
	}
	profile, err := accountProfile(root, id)
	if err != nil {
		return false
	}
	info, err := os.Stat(filepath.Join(profile, "Default", "Preferences"))
	return err == nil && !info.IsDir()
}

type matrixInput struct {
	ID, Name, Username, UID, Region, Kind, Offset, Destination, Token string
	Proxy                                                             *string
	ReviewDays                                                        int
}

func matrixAction(action string, raw json.RawMessage) (any, error) {
	switch {
	case strings.HasPrefix(action, "publish."):
		return publishingAction(action, raw)
	case strings.HasPrefix(action, "proxy."):
		return matrixProxyAction(action, raw)

	}
	var input matrixInput
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, errors.New("操作参数无效")
	}
	switch action {
	case "snapshot":
		return matrixSnapshot(), nil
	case "account.addQR":
		return addQRAccount()
	case "account.save":
		return matrixSaveAccount(input)
	case "account.remove":
		return nil, matrixRemoveAccount(input.ID)
	case "settings.save":
		if input.ReviewDays < 1 || input.ReviewDays > 365 {
			return nil, errors.New("会话复核间隔必须为 1–365 天")
		}
		previous := state.Settings
		state.Settings.ReviewDays = input.ReviewDays
		if err := saveMatrix(); err != nil {
			state.Settings = previous
			return nil, err
		}
		return nil, nil
	}
	a := findAccount(input.ID)
	if a == nil {
		return nil, errors.New("请选择一个已保存的账号")
	}
	switch action {
	case "account.qr":
		if err := openAccountBrowser(*a, tiktokQR); err != nil {
			return nil, err
		}
		return nil, matrixRecordSession(a, action)
	case "account.open":
		targets := map[string]string{"studio": tiktokStudio, "upload": tiktokStudio + "/upload"}
		target := targets[input.Destination]
		if target == "" {
			return nil, errors.New("该官方入口不可用")
		}
		return nil, openAccountBrowser(*a, target)
	case "account.confirm":
		if !matrixHasProfile(a.ID) {
			return nil, errors.New("请先打开二维码页面并完成扫码")
		}
		return nil, matrixRecordSession(a, action)
	case "account.invalidate":
		return nil, matrixRecordSession(a, action)
	case "account.network":
		return matrixCheckNetwork(*a)
	case "analytics.read":
		return nil, matrixReadAnalytics(*a, strings.TrimSpace(input.Token))
	case "analytics.export":
		return matrixExportAnalytics(a.ID)
	default:
		return nil, errors.New("未知操作")
	}
}

func matrixSaveAccount(in matrixInput) (string, error) {
	name, username, accountUID, region := strings.TrimSpace(in.Name), strings.TrimSpace(in.Username), strings.TrimSpace(in.UID), strings.TrimSpace(in.Region)
	if name == "" || len([]rune(name)) > 80 || len(username) > 120 || len(accountUID) > 120 || len(region) > 120 {
		return "", errors.New("请填写账号备注，并检查资料长度")
	}
	if !validOffset(in.Offset) || (in.Kind != "内容") {
		return "", errors.New("请选择账号类型，并指定有效的 UTC 偏移")
	}
	for _, existing := range state.Accounts {
		if accountUID != "" && existing.UID == accountUID && existing.ID != in.ID {
			return "", errors.New("这个 UID 已属于另一个本地账号")
		}
	}
	var a Account
	if in.ID != "" {
		existing := findAccount(in.ID)
		if existing == nil {
			return "", errors.New("账号不存在")
		}
		a = *existing
	} else {
		a.ID = uid()
	}
	if in.Proxy != nil {
		if _, err := proxyURL(*in.Proxy); err != nil {
			return "", err
		}
		encrypted, err := protect(strings.TrimSpace(*in.Proxy), false)
		if err != nil {
			return "", err
		}
		a.ProxyEncrypted = encrypted
	}
	a.Name, a.Username, a.UID, a.Region = name, strings.TrimPrefix(username, "@"), accountUID, region
	a.Kind, a.Offset = in.Kind, in.Offset
	previous := slices.Clone(state.Accounts)
	if existing := findAccount(a.ID); existing != nil {
		*existing = a
	} else {
		state.Accounts = append(state.Accounts, a)
	}
	if err := saveMatrix(); err != nil {
		state.Accounts = previous
		return "", err
	}
	return a.ID, nil
}

func matrixRemoveAccount(id string) error {
	if findAccount(id) == nil {
		return errors.New("账号不存在")
	}
	accounts, videos, analytics := slices.Clone(state.Accounts), slices.Clone(state.Videos), state.Analytics[id]
	state.Accounts = slices.DeleteFunc(state.Accounts, func(a Account) bool { return a.ID == id })
	for i := range state.Videos {
		if state.Videos[i].Account == id {
			state.Videos[i].Account = ""
		}
	}
	delete(state.Analytics, id)
	if err := saveMatrix(); err != nil {
		state.Accounts, state.Videos = accounts, videos
		if analytics.SyncedAt != "" {
			state.Analytics[id] = analytics
		}
		return err
	}
	stopCore(id)
	return nil
}

func matrixRecordSession(a *Account, action string) error {
	previous := *a
	now := time.Now().UTC().Format(time.RFC3339)
	switch action {
	case "account.qr":
		a.QRAt = now
	case "account.confirm":
		a.SessionConfirmedAt = now
	case "account.invalidate":
		a.SessionConfirmedAt = ""
	}
	if err := saveMatrix(); err != nil {
		*a = previous
		return err
	}
	return nil
}

func matrixCheckNetwork(a Account) (matrixNetwork, error) {
	lastNetwork = matrixNetwork{Account: a.ID, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	proxy, err := accountProxy(a)
	if err != nil {
		return lastNetwork, err
	}
	c := client(proxy)
	c.Timeout = 9 * time.Second
	defer c.CloseIdleConnections()
	start := time.Now()
	resp, err := c.Get("https://open.tiktokapis.com/v2/user/info/?fields=open_id")
	if err != nil {
		return lastNetwork, errors.New("TikTok API 无响应，请检查账号代理与网络连接")
	}
	resp.Body.Close()
	lastNetwork.Status, lastNetwork.Delay = resp.StatusCode, int(time.Since(start).Milliseconds())
	return lastNetwork, nil
}

func matrixTikTokRequest(c *http.Client, method, path, token string, body []byte, response any) error {
	req, err := http.NewRequest(method, "https://open.tiktokapis.com"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return errors.New("TikTok API 请求失败，请检查账号代理和网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("TikTok API 返回 HTTP %d，请核对授权权限及有效期", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(response); err != nil {
		return errors.New("TikTok API 返回的数据无法读取")
	}
	return nil
}

func matrixReadAnalytics(a Account, token string) error {
	if token == "" || len(token) > 4000 || strings.ContainsAny(token, "\r\n") {
		return errors.New("请输入 TikTok 官方 Access Token")
	}
	proxy, err := accountProxy(a)
	if err != nil {
		return err
	}
	c := client(proxy)
	c.Timeout = 8 * time.Second
	defer c.CloseIdleConnections()
	var user struct {
		Data struct {
			User struct {
				OpenID string `json:"open_id"`
			} `json:"user"`
		} `json:"data"`
		Error struct{ Code string }
	}
	if err := matrixTikTokRequest(c, "GET", "/v2/user/info/?fields=open_id", token, nil, &user); err != nil {
		return err
	}
	if user.Data.User.OpenID == "" || (user.Error.Code != "" && user.Error.Code != "ok") {
		return errors.New("无法确认授权的 TikTok 账号，请核对 user.info.basic 权限")
	}
	previous, existed := state.Analytics[a.ID]
	if previous.Owner != "" && previous.Owner != user.Data.User.OpenID {
		return errors.New("该授权令牌属于另一个 TikTok 账号")
	}
	entry := MatrixAnalytics{Owner: user.Data.User.OpenID, SyncedAt: time.Now().UTC().Format(time.RFC3339), Videos: []MatrixWork{}}
	var cursor int64
	for page := 0; page < 10; page++ {
		var batch struct {
			Data struct {
				Videos []MatrixWork
				Cursor int64
				More   bool `json:"has_more"`
			}
			Error struct{ Code string }
		}
		payload := []byte(fmt.Sprintf(`{"max_count":20,"cursor":%d}`, cursor))
		const query = "/v2/video/list/?fields=id,title,create_time,view_count,like_count,comment_count,share_count,share_url"
		if err := matrixTikTokRequest(c, "POST", query, token, payload, &batch); err != nil {
			return err
		}
		if batch.Error.Code != "" && batch.Error.Code != "ok" {
			return errors.New("无法读取作品，请核对 video.list 权限及令牌有效期")
		}
		entry.Videos = append(entry.Videos, batch.Data.Videos...)
		entry.Truncated = batch.Data.More
		if !batch.Data.More || batch.Data.Cursor == cursor {
			break
		}
		cursor = batch.Data.Cursor
	}
	if state.Analytics == nil {
		state.Analytics = make(map[string]MatrixAnalytics)
	}
	state.Analytics[a.ID] = entry
	if err := saveMatrix(); err != nil {
		if existed {
			state.Analytics[a.ID] = previous
		} else {
			delete(state.Analytics, a.ID)
		}
		return err
	}
	return nil
}

func matrixExportAnalytics(id string) (int, error) {
	entry, ok := state.Analytics[id]
	if !ok {
		return 0, errors.New("请先读取此账号的公开作品")
	}
	files := pick(false, true, "CSV|*.csv|")
	if len(files) == 0 {
		return 0, nil
	}
	rows := [][]string{{"id", "title", "created_utc", "views", "likes", "comments", "shares", "url"}}
	for _, v := range entry.Videos {
		rows = append(rows, []string{csvSafe(v.ID), csvSafe(v.Title), time.Unix(v.Created, 0).UTC().Format(time.RFC3339), strconv.FormatInt(v.Views, 10), strconv.FormatInt(v.Likes, 10), strconv.FormatInt(v.Replies, 10), strconv.FormatInt(v.Shares, 10), csvSafe(v.URL)})
	}
	return len(entry.Videos), csvWrite(files[0], rows)
}
