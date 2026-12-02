# TikTok Matrix

Windows x64 本地 TikTok 多账号工作台，当前代码版本 V4.3。

## 功能

- TikTok 官方扫码窗口及按账号隔离的 WebView2 登录资料。
- 账号资料显示、视频素材管理、批量文案、CSV 导入导出及本地排期。
- Mihomo 订阅导入、节点绑定、全局／规则／直连模式和 TikTok 首页采样测速。
- 官方 Clash Verge 完整客户端入口，使用独立窗口和独立配置。

## 运行与构建

在 Windows 10/11 x64 上运行 `TikTokMatrix.exe`，需要 Microsoft Edge WebView2 Runtime。

源码构建需要 Go 1.23 或更高版本。

```powershell
go test ./...
go build -trimpath -ldflags="-H windowsgui -s -w" -o TikTokMatrix.exe .
```

GitHub 仓库保存源码、测试、网页资源和许可证。运行时二进制由 `.gitignore` 排除，本地完整项目包包含运行依赖。

- `bin/mihomo-windows-amd64-compatible.exe` 来自 MetaCubeX/mihomo 官方 Windows compatible 发行包。
- `ClashVerge/` 来自官方 Clash Verge Rev v2.5.10 Windows 发行包。
- 原始依赖源码和许可证位于 `third_party/`，详细来源见 `THIRD-PARTY-NOTICES.txt`。

## 登录与数据范围

账号数据保存在 `%APPDATA%\TikTokMatrix`。浏览器会话在 `qr-profiles/` 下按账号隔离，平台决定实际登录有效期。新账号存在订阅时默认使用第一个订阅的第一个节点，可在代理页调整。

当前登录资料识别依赖 TikTok 页面内容，真实账号环境中仍存在识别不到昵称和 UID 的问题，尚未完成完整端到端验证。

官方作品 API 需要 TikTok 开发者应用授权。当前 OAuth 自动获取和刷新 Access Token 的流程尚未接入，网页扫码 Cookie 与官方 API Token 分别管理。

实际上传和发布需在 TikTok 官方页面完成，本地排期和发布标记供运营记录使用。TikTok Shop 业务模块已删除。

## 测试

默认 `go test ./...` 使用本地模拟数据。可按需开启以下实机检查。

- `TIKTOK_TEST_WEBVIEW=1`，原生 WebView2 窗口和会话隔离。
- `TIKTOK_TEST_MIHOMO=1`，附带内核的实际加载和模式切换。
- `TIKTOK_TEST_CHROMIUM=1`，临时 Chrome 资料的 Cookie 持久化。
- `TIKTOK_TEST_EXISTING_SUB=1`，使用本机已有订阅测试前两个节点到 TikTok 的连接，会产生实际网络请求。

## 许可证

组合程序源码按 GPL-3.0-or-later 提供，见 `LICENSE`。第三方组件保留各自许可证与来源说明。

- https://github.com/clash-verge-rev/clash-verge-rev
- https://github.com/MetaCubeX/mihomo
- https://github.com/jchv/go-webview2