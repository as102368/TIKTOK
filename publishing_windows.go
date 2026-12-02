package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

type MediaDetails struct {
	Group, ProductURL, Notes, UpdatedAt, PublishedAt string
	Duration                                         float64
	Width, Height                                    int
	FileSize                                         int64
}

type MediaImportRecord struct {
	Name, At string
	Count    int
}

var shellForMedia = syscall.NewLazyDLL("shell32.dll")

type publishInput struct {
	IDs                                                         []string
	Account, Start, Status, Mode, Prefix, Suffix, Find, Replace string
	Title, Caption, Tags, Group, Notes, ProductURL              string
	Instruction, Model, Key                                     string
	Interval, Width, Height                                     int
	Duration                                                    float64
	Single, IncludeCaption                                      bool
}

func publishingAction(action string, payload json.RawMessage) (any, error) {
	var in publishInput
	if len(payload) > 0 {
		if err := json.Unmarshal(payload, &in); err != nil {
			return nil, errors.New("视频操作参数无效")
		}
	}
	now := time.Now()
	switch action {
	case "publish.import":
		if in.Account != "" && findAccount(in.Account) == nil {
			return nil, errors.New("请选择现有账号")
		}
		paths := pick(true, false, "视频|*.mp4;*.mov;*.webm;*.m4v;*.mkv;*.avi|")
		if len(paths) == 0 {
			return map[string]bool{"cancelled": true}, nil
		}
		added := 0
		err := commitPublication(func() error {
			added = importMediaPaths(&state, paths, in.Account, now)
			return nil
		})
		return map[string]int{"count": added}, err
	case "publish.edit", "publish.assign", "publish.schedule", "publish.status", "publish.delete", "publish.metadata":
		err := commitPublication(func() error {
			return applyPublishChanges(&state, strings.TrimPrefix(action, "publish."), in, now)
		})
		return nil, err
	case "publish.open", "publish.copy", "publish.upload":
		indexes, err := selectedMedia(state.Videos, in.IDs)
		if err != nil || len(indexes) != 1 {
			return nil, errors.New("请选择一个视频")
		}
		v := state.Videos[indexes[0]]
		switch action {
		case "publish.open":
			if !mediaFileExists(v.Path) {
				return nil, errors.New("无法打开原始视频文件")
			}
			result := call(shellForMedia, "ShellExecuteW", hwnd, p("open"), p(v.Path), 0, 0, 1)
			if result <= 32 {
				return nil, errors.New("无法用系统播放器打开视频")
			}
		case "publish.copy":
			clip(strings.TrimSpace(v.Caption + " " + v.Tags))
		case "publish.upload":
			account := findAccount(v.Account)
			if account == nil {
				return nil, errors.New("请先分配要用于发布的账号")
			}
			if !mediaFileExists(v.Path) {
				return nil, errors.New("找不到原始视频文件")
			}
			if err := openAccountBrowser(*account, tiktokStudio+"/upload"); err != nil {
				return nil, err
			}
			clip(strings.TrimSpace(v.Caption + " " + v.Tags))
		}
		return nil, nil
	case "publish.csv":
		return publicationCSV(in, now)
	case "publish.rewrite":
		return rewritePublishCaption(in)
	default:
		return nil, errors.New("未知的视频操作")
	}
}

func commitPublication(change func() error) error {
	beforeVideos, beforeLibrary := state.Videos, state.Library
	beforeImports := state.LibraryImports
	state.Videos = slices.Clone(state.Videos)
	state.Library = make(map[string]MediaDetails, len(beforeLibrary))
	for id, item := range beforeLibrary {
		state.Library[id] = item
	}
	err := change()
	if err == nil {
		err = saveMatrix()
	}
	if err != nil {
		state.Videos, state.Library = beforeVideos, beforeLibrary
		state.LibraryImports = beforeImports
	}
	return err
}

func mediaFileExists(path string) bool {
	if !supportedMediaPath(path) {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func supportedMediaPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".webm", ".m4v", ".mkv", ".avi":
		return true
	default:
		return false
	}
}

func importMediaPaths(s *Store, paths []string, account string, at time.Time) int {
	seen := make(map[string]bool, len(s.Videos))
	for _, v := range s.Videos {
		if v.Account == account {
			seen[strings.ToLower(filepath.Clean(v.Path))] = true
		}
	}
	if s.Library == nil {
		s.Library = make(map[string]MediaDetails)
	}
	count := 0
	for _, path := range paths {
		key := strings.ToLower(filepath.Clean(path))
		if seen[key] || !supportedMediaPath(path) {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		seen[key] = true
		id := uid()
		s.Videos = append(s.Videos, Video{ID: id, Account: account, Path: path, Title: strings.TrimSuffix(info.Name(), filepath.Ext(info.Name())), Status: "待排期"})
		s.Library[id] = MediaDetails{FileSize: info.Size(), UpdatedAt: at.Format(time.RFC3339)}
		count++
	}
	return count
}

func selectedMedia(videos []Video, ids []string) ([]int, error) {
	if len(ids) == 0 {
		return nil, errors.New("请先选择视频")
	}
	if len(ids) > len(videos) {
		return nil, errors.New("视频选择已变更，请重新选择")
	}
	lookup := make(map[string]int, len(videos))
	for i, v := range videos {
		lookup[v.ID] = i
	}
	seen := make(map[string]bool, len(ids))
	result := make([]int, 0, len(ids))
	for _, id := range ids {
		i, ok := lookup[id]
		if !ok || seen[id] {
			return nil, errors.New("视频选择已变更，请重新选择")
		}
		result = append(result, i)
		seen[id] = true
	}
	return result, nil
}

func applyPublishChanges(s *Store, action string, in publishInput, at time.Time) error {
	indexes, err := selectedMedia(s.Videos, in.IDs)
	if err != nil {
		return err
	}
	accounts := make(map[string]bool, len(s.Accounts))
	for _, a := range s.Accounts {
		accounts[a.ID] = true
	}
	if action == "assign" && in.Account != "" && !accounts[in.Account] {
		return errors.New("待分配的账号已经不存在")
	}
	var starts time.Time
	if action == "schedule" {
		starts, err = time.Parse("2006-01-02T15:04", in.Start)
		if err != nil || in.Interval < 1 || in.Interval > 10080 {
			return errors.New("请输入有效的开始时间和 1 至 10080 分钟的间隔")
		}
		for _, index := range indexes {
			v := s.Videos[index]
			if !accounts[v.Account] {
				return errors.New("请先为全部所选视频分配账号")
			}
			if v.Status == "人工确认已发布" || v.Status == "人工确认已提交" {
				return errors.New("请先重置已提交或已发布视频的任务状态")
			}
		}
	}
	if action == "assign" {
		for _, index := range indexes {
			v := s.Videos[index]
			if v.Account != in.Account && (v.Status == "人工确认已发布" || v.Status == "人工确认已提交") {
				return errors.New("请先重置已提交或已发布视频的任务状态")
			}
		}
	}
	if s.Library == nil {
		s.Library = make(map[string]MediaDetails)
	}
	if action == "delete" {
		removed := make(map[string]bool, len(indexes))
		for _, index := range indexes {
			id := s.Videos[index].ID
			removed[id] = true
			delete(s.Library, id)
		}
		s.Videos = slices.DeleteFunc(s.Videos, func(v Video) bool { return removed[v.ID] })
		return nil
	}
	// Validate all results first so a lengthy text or invalid URL cannot partially edit a batch.
	videos := make([]Video, len(indexes))
	details := make([]MediaDetails, len(indexes))
	for j, index := range indexes {
		v := s.Videos[index]
		item := s.Library[v.ID]
		switch action {
		case "assign":
			if v.Account != in.Account {
				v.Account, v.Schedule, v.Status = in.Account, "", "待排期"
			}
		case "schedule":
			v.Schedule = starts.Add(time.Duration(j) * time.Duration(in.Interval) * time.Minute).Format("2006-01-02 15:04")
			v.Status = "已排期·本地"
		case "edit":
			if err := applyMediaText(&v, &item, in); err != nil {
				return err
			}
		case "status":
			if in.Status != "reset" && v.Account == "" {
				return errors.New("请先为全部所选视频分配账号")
			}
			if err := recordPublicationStatus(&v, &item, in.Status, at); err != nil {
				return err
			}
		case "metadata":
			if in.Duration <= 0 || in.Duration > 864000 || math.IsNaN(in.Duration) ||
				in.Width <= 0 || in.Height <= 0 || in.Width > 16384 || in.Height > 16384 {
				return errors.New("视频尺寸或时长无效")
			}
			item.Duration, item.Width, item.Height = in.Duration, in.Width, in.Height
			if info, err := os.Stat(v.Path); err == nil {
				item.FileSize = info.Size()
			}
		default:
			return errors.New("未知的视频操作")
		}
		item.UpdatedAt = at.Format(time.RFC3339)
		videos[j], details[j] = v, item
	}
	for j, index := range indexes {
		s.Videos[index] = videos[j]
		s.Library[videos[j].ID] = details[j]
	}
	return nil
}

func recordPublicationStatus(v *Video, item *MediaDetails, status string, at time.Time) error {
	switch status {
	case "published":
		if v.Status != "人工确认已发布" || item.PublishedAt == "" {
			item.PublishedAt = at.UTC().Format(time.RFC3339)
		}
		v.Status = "人工确认已发布"
		return nil
	case "submitted":
		v.Status = "人工确认已提交"
	case "failed":
		v.Status = "发布失败·人工记录"
	case "reset":
		v.Status = "待排期"
		if v.Schedule != "" {
			v.Status = "已排期·本地"
		}
	default:
		return errors.New("未知的发布状态")
	}
	item.PublishedAt = ""
	return nil
}

func applyMediaText(v *Video, item *MediaDetails, in publishInput) error {
	switch in.Mode {
	case "fields":
		if in.Single || in.Title != "" {
			v.Title = strings.TrimSpace(in.Title)
		}
		if in.Single || in.Caption != "" {
			v.Caption = strings.TrimSpace(in.Caption)
		}
		if in.Single || in.Tags != "" {
			v.Tags = mergeMediaTags(in.Tags)
		}
		if in.Single || in.Group != "" {
			item.Group = strings.TrimSpace(in.Group)
		}
		if in.Single || in.Notes != "" {
			item.Notes = strings.TrimSpace(in.Notes)
		}
		if in.Single || in.ProductURL != "" {
			item.ProductURL = strings.TrimSpace(in.ProductURL)
		}
	case "wrap":
		v.Title = in.Prefix + v.Title + in.Suffix
		if in.IncludeCaption {
			v.Caption = in.Prefix + v.Caption + in.Suffix
		}
	case "replace":
		if in.Find == "" {
			return errors.New("请输入要查找的文字")
		}
		v.Title = strings.ReplaceAll(v.Title, in.Find, in.Replace)
		v.Caption = strings.ReplaceAll(v.Caption, in.Find, in.Replace)
	case "tags":
		v.Tags = mergeMediaTags(v.Tags + " " + in.Tags)
	case "ai":
		v.Caption = strings.TrimSpace(in.Caption)
	default:
		return errors.New("未知的文案编辑方式")
	}
	return validateMediaText(*v, *item)
}

func validateMediaText(v Video, item MediaDetails) error {
	if utf8.RuneCountInString(v.Title) > 100 || utf8.RuneCountInString(v.Caption) > 2000 ||
		utf8.RuneCountInString(item.Notes) > 500 || utf8.RuneCountInString(item.Group) > 50 || len(strings.Fields(v.Tags)) > 30 {
		return errors.New("标题最多 100 字、文案 2000 字、备注 500 字、分组 50 字、话题 30 个")
	}
	if item.ProductURL != "" {
		link, err := url.Parse(item.ProductURL)
		if err != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil {
			return errors.New("商品链接须为有效的 HTTPS 地址")
		}
	}
	return nil
}

func mergeMediaTags(input string) string {
	seen := make(map[string]bool)
	var result []string
	for _, tag := range strings.FieldsFunc(input, func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '，' }) {
		tag = strings.TrimLeft(tag, "#")
		key := strings.ToLower(tag)
		if tag != "" && !seen[key] {
			result = append(result, "#"+tag)
			seen[key] = true
		}
	}
	return strings.Join(result, " ")
}

var libraryCSVColumns = []string{"id", "path", "title", "caption", "tags", "schedule", "utc_offset", "status", "account", "group", "product_url", "notes"}

func publicationCSV(in publishInput, at time.Time) (any, error) {
	switch in.Mode {
	case "export", "template":
		rows := [][]string{libraryCSVColumns}
		if in.Mode == "export" {
			indexes, err := selectedMedia(state.Videos, in.IDs)
			if err != nil {
				return nil, err
			}
			for _, index := range indexes {
				v := state.Videos[index]
				item := state.Library[v.ID]
				name, offset := "", ""
				if a := findAccount(v.Account); a != nil {
					name, offset = a.Name, a.Offset
				}
				row := []string{v.ID, v.Path, v.Title, v.Caption, v.Tags, v.Schedule, offset, v.Status, name, item.Group, item.ProductURL, item.Notes}
				for i, cell := range row {
					row[i] = csvMediaCell(cell)
				}
				rows = append(rows, row)
			}
		}
		paths := pick(false, true, "CSV|*.csv|")
		if len(paths) == 0 {
			return map[string]bool{"cancelled": true}, nil
		}
		return map[string]int{"count": len(rows) - 1}, csvWrite(paths[0], rows)
	case "import":
		paths := pick(false, false, "CSV|*.csv|")
		if len(paths) == 0 {
			return map[string]bool{"cancelled": true}, nil
		}
		file, err := os.Open(paths[0])
		if err != nil {
			return nil, err
		}
		defer file.Close()
		const limit = 16 << 20
		data, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil || len(data) > limit {
			return nil, errors.New("无法读取 CSV，文件大小须在 16 MB 以内")
		}
		reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
		rows, err := reader.ReadAll()
		if err != nil || len(rows) < 2 {
			return nil, errors.New("CSV 格式无效或没有数据行")
		}
		updated := 0
		err = commitPublication(func() error {
			updated, err = importPublicationCSV(&state, rows, at)
			if err != nil {
				return err
			}
			const maxImportRecords = 50
			records := state.LibraryImports
			if len(records) >= maxImportRecords {
				records = records[len(records)-maxImportRecords+1:]
			}
			state.LibraryImports = append(slices.Clone(records), MediaImportRecord{
				Name:  filepath.Base(paths[0]),
				At:    at.Format(time.RFC3339),
				Count: updated,
			})
			return nil
		})
		return map[string]int{"count": updated}, err
	default:
		return nil, errors.New("未知的 CSV 操作")
	}
}

func importPublicationCSV(s *Store, rows [][]string, at time.Time) (int, error) {
	if len(rows) < 2 {
		return 0, errors.New("CSV 缺少数据行")
	}
	columns := make(map[string]int, len(rows[0]))
	for i, name := range rows[0] {
		columns[strings.ToLower(strings.TrimSpace(name))] = i
	}
	if _, path := columns["path"]; !path {
		if _, id := columns["id"]; !id {
			return 0, errors.New("CSV 需要 id 或 path 列")
		}
	}
	byID := make(map[string]int, len(s.Videos))
	byPath := make(map[string][]int, len(s.Videos))
	for i, v := range s.Videos {
		byID[v.ID] = i
		path := strings.ToLower(filepath.Clean(v.Path))
		byPath[path] = append(byPath[path], i)
	}
	if s.Library == nil {
		s.Library = make(map[string]MediaDetails)
	}
	touched := map[int]bool{}
	for _, row := range rows[1:] {
		if len(row) != len(rows[0]) {
			return 0, errors.New("CSV 数据列数与标题列不匹配")
		}
		var indexes []int
		if c, ok := columns["id"]; ok && row[c] != "" {
			if i, exists := byID[row[c]]; exists {
				indexes = []int{i}
			}
		} else if c, exists := columns["path"]; exists && row[c] != "" {
			indexes = byPath[strings.ToLower(filepath.Clean(csvMediaValue(row[c])))]
			if len(indexes) > 1 {
				return 0, errors.New("CSV 路径匹配了多个视频，请使用导出文件中的 id 列")
			}
		}
		for _, i := range indexes {
			v := &s.Videos[i]
			item := s.Library[v.ID]
			fields := map[string]*string{"title": &v.Title, "caption": &v.Caption, "tags": &v.Tags, "group": &item.Group, "notes": &item.Notes, "product_url": &item.ProductURL}
			for key, out := range fields {
				if c, ok := columns[key]; ok {
					*out = csvMediaValue(row[c])
				}
			}
			if err := validateMediaText(*v, item); err != nil {
				return 0, err
			}
			item.UpdatedAt = at.Format(time.RFC3339)
			s.Library[v.ID] = item
			touched[i] = true
		}
	}
	return len(touched), nil
}

func csvMediaCell(value string) string {
	if strings.HasPrefix(value, "'") {
		return "'" + value
	}
	return csvSafe(value)
}

func csvMediaValue(value string) string {
	if strings.HasPrefix(value, "''") || len(value) > 1 && value[0] == '\'' && csvSafe(value[1:]) == value {
		return value[1:]
	}
	return value
}

func rewritePublishCaption(in publishInput) (any, error) {
	key := strings.TrimSpace(in.Key)
	if key == "" {
		key = os.Getenv("OPENAI_API_KEY")
	}
	if key == "" || len(key) > 512 || strings.ContainsAny(key, "\r\n") {
		return nil, errors.New("请输入可用的 OpenAI API Key")
	}
	if in.Caption == "" || utf8.RuneCountInString(in.Caption) > 2000 || utf8.RuneCountInString(in.Instruction) > 500 {
		return nil, errors.New("文案必须为 1 至 2000 字，改写要求不超过 500 字")
	}
	model := strings.TrimSpace(in.Model)
	if model == "" {
		model = "gpt-5-mini"
	}
	data, err := json.Marshal(map[string]any{
		"model":             model,
		"store":             false,
		"max_output_tokens": 4096,
		"instructions":      "你是运营文案编辑。改写用户给出的原文，保留事实和语言，不添加未经提供的承诺或数据，只输出改写后的文案。",
		"input":             "改写要求：\n" + in.Instruction + "\n\n原文：\n" + in.Caption,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, "https://api.openai.com/v1/responses", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接 OpenAI，请检查网络")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("OpenAI 返回 HTTP %d，请检查 Key、模型权限和余额", response.StatusCode)
	}
	var result struct {
		Status string
		Output []struct {
			Content []struct{ Type, Text string }
		}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&result); err != nil {
		return nil, errors.New("无法读取 OpenAI 改写结果")
	}
	if result.Status != "completed" {
		return nil, errors.New("AI 生成未完成，请重试")
	}
	var text []string
	for _, output := range result.Output {
		for _, part := range output.Content {
			if part.Type == "output_text" {
				text = append(text, part.Text)
			}
		}
	}
	if caption := strings.TrimSpace(strings.Join(text, "\n")); caption != "" {
		return map[string]string{"caption": caption}, nil
	}
	return nil, errors.New("AI 未返回可用文案")
}
