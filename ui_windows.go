//go:build windows

package main

import (
	"syscall"
	"time"
	"unsafe"
)

type themeRole uintptr

const (
	themeText themeRole = iota
	themeMuted
	themeHeading
	themeTitle
	themeAccent
	themePrimary
	themeDanger
	themePanel
	themePanelText
	themePanelMuted
	themePanelHeading
	themeAction
	themeInputMuted
)

// Windows stores COLORREF values in BGR byte order.
const (
	colorCanvas    = 0x100e0c
	colorPanel     = 0x1b1713
	colorInput     = 0x231e19
	colorBorder    = 0x37312b
	colorText      = 0xf3f2ef
	colorMuted     = 0xb7ada1
	colorAccent    = 0xc7df62
	colorAccentInk = 0x232019
	colorTeal      = 0x36402a
	colorDanger    = 0xa8a1ff
	colorHover     = 0x352e27
)

const (
	workspaceMinWidth    = 944
	workspaceMinHeight   = 604
	workspaceAccountName = 120
	workspaceSession     = 119
)

var (
	themeDWM        = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	themeUxt        = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")
	themeDPI        = syscall.NewLazyDLL("user32.dll").NewProc("GetDpiForSystem")
	themeCommon     = syscall.NewLazyDLL("comctl32.dll")
	themeBrushes    = map[uintptr]uintptr{}
	themePanels     = map[uintptr][]themeRect{}
	themeFonts      = map[themeRole]uintptr{}
	themeScale      = 96
	themeButtonProc uintptr
	themeFieldProc  uintptr
)

type themeRect struct{ Left, Top, Right, Bottom int32 }
type themePoint struct{ X, Y int32 }
type themeMinMax struct {
	Reserved, MaxSize, MaxPosition, MinTrack, MaxTrack themePoint
}
type themePaint struct {
	dc              uintptr
	erase           int32
	area            themeRect
	restore, update int32
	reserved        [32]byte
}
type themeDraw struct {
	kind, id, index, action, state uint32
	window, dc                     uintptr
	area                           themeRect
	itemData                       uintptr
}
type themeMeasure struct {
	kind, id, index, width, height uint32
	itemData                       uintptr
}
type themeTrack struct {
	size, flags uint32
	window      uintptr
	timeout     uint32
}

func themeUnits(n int) int { return n * themeScale / 96 }

func themeBox(x, y, width, height int) themeRect {
	return themeRect{int32(x), int32(y), int32(x + width), int32(y + height)}
}

func themeBrush(color uintptr) uintptr {
	if brush := themeBrushes[color]; brush != 0 {
		return brush
	}
	brush := call(g, "CreateSolidBrush", color)
	themeBrushes[color] = brush
	return brush
}

func themeFont(height, weight int) uintptr {
	return call(g, "CreateFontW", uintptr(-themeUnits(height)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, p("Microsoft YaHei UI"))
}

func themeWorkArea() themeRect {
	var area themeRect
	if call(u, "SystemParametersInfoW", 0x0030, 0, uintptr(unsafe.Pointer(&area)), 0) != 0 { // SPI_GETWORKAREA
		return area
	}
	return themeBox(0, 0, int(call(u, "GetSystemMetrics", 0)), int(call(u, "GetSystemMetrics", 1)))
}

func themeEnsureFonts() {
	if themeFonts[themeText] != 0 {
		return
	}
	if themeDPI.Find() == nil {
		dpi, _, _ := themeDPI.Call()
		if dpi != 0 {
			themeScale = int(dpi)
		}
	}
	work := themeWorkArea()
	fitWidth := (int(work.Right-work.Left) - 34) * 96 / workspaceMinWidth
	fitHeight := (int(work.Bottom-work.Top) - 76) * 96 / workspaceMinHeight
	themeScale = min(themeScale, max(72, min(fitWidth, fitHeight)))
	themeFonts[themeText] = themeFont(15, 400)
	themeFonts[themeHeading] = themeFont(17, 600)
	themeFonts[themeTitle] = themeFont(28, 700)
	themeFonts[themePrimary] = themeFont(15, 600)
	font = themeFonts[themeText]
	themeButtonProc = syscall.NewCallback(themeButtonMessage)
	themeFieldProc = syscall.NewCallback(themeFieldMessage)
}

func themeRoleOf(h uintptr) themeRole {
	return themeRole(call(u, "GetPropW", h, p("MatrixControlThemeRole")))
}

func themeSetRole(h uintptr, role themeRole) {
	if h == 0 {
		return
	}
	themeEnsureFonts()
	if role == themeText {
		call(u, "RemovePropW", h, p("MatrixControlThemeRole"))
	} else {
		call(u, "SetPropW", h, p("MatrixControlThemeRole"), uintptr(role))
	}
	fontRole := role
	if role == themePanelHeading {
		fontRole = themeHeading
	}
	f := themeFonts[fontRole]
	if f == 0 {
		f = font
	}
	call(u, "SendMessageW", h, 0x0030, f, 1) // WM_SETFONT
	call(u, "InvalidateRect", h, 0, 0)
}

func themeWindow(h uintptr) {
	themeEnsureFonts()
	if themeDWM.Find() == nil {
		enabled := uint32(1)
		if result, _, _ := themeDWM.Call(h, 20, uintptr(unsafe.Pointer(&enabled)), 4); result != 0 {
			themeDWM.Call(h, 19, uintptr(unsafe.Pointer(&enabled)), 4)
		}
	}
}

func handleThemeControl(parent uintptr, id int, class, text string, style uintptr, x, y, width, height int) uintptr {
	themeEnsureFonts()
	const ownerDrawFixed = 0x0010
	switch class {
	case "BUTTON":
		style = style&^0xf | 0xb // BS_OWNERDRAW
	case "LISTBOX":
		style = style | ownerDrawFixed | 0x0040 | 0x0100 // LBS_HASSTRINGS | LBS_NOINTEGRALHEIGHT
	}
	h := call(u, "CreateWindowExW", 0, p(class), p(text), WS_CHILD|WS_VISIBLE|style, uintptr(x), uintptr(y), uintptr(width), uintptr(height), parent, uintptr(id), 0, 0)
	if h == 0 {
		return 0
	}
	themeSetRole(h, themeText)
	switch class {
	case "BUTTON":
		call(themeCommon, "SetWindowSubclass", h, themeButtonProc, 1, 0)
	case "LISTBOX", "EDIT", "COMBOBOX":
		if themeUxt.Find() == nil {
			themeUxt.Call(h, p("DarkMode_Explorer"), 0)
		}
		if class == "EDIT" {
			margin := uintptr(themeUnits(7))
			call(u, "SendMessageW", h, 0x00d3, 3, margin|(margin<<16)) // EM_SETMARGINS
		}
		if style&WS_BORDER != 0 && class != "COMBOBOX" {
			call(themeCommon, "SetWindowSubclass", h, themeFieldProc, 1, 0)
		}
	}
	return h
}

func themeButtonMessage(h, m, wp, lp, id, _ uintptr) uintptr {
	switch m {
	case 0x0200: // WM_MOUSEMOVE
		if call(u, "GetPropW", h, p("MatrixButtonHover")) == 0 {
			track := themeTrack{flags: 2, window: h} // TME_LEAVE
			track.size = uint32(unsafe.Sizeof(track))
			if call(u, "TrackMouseEvent", uintptr(unsafe.Pointer(&track))) != 0 {
				call(u, "SetPropW", h, p("MatrixButtonHover"), 1)
				call(u, "InvalidateRect", h, 0, 0)
			}
		}
	case 0x02a3: // WM_MOUSELEAVE
		call(u, "RemovePropW", h, p("MatrixButtonHover"))
		call(u, "InvalidateRect", h, 0, 0)
	case 0x0082: // WM_NCDESTROY
		call(u, "RemovePropW", h, p("MatrixButtonHover"))
		call(themeCommon, "RemoveWindowSubclass", h, themeButtonProc, id)
	}
	return call(themeCommon, "DefSubclassProc", h, m, wp, lp)
}

func themeFieldMessage(h, m, wp, lp, id, _ uintptr) uintptr {
	if m == 0x0082 { // WM_NCDESTROY
		call(themeCommon, "RemoveWindowSubclass", h, themeFieldProc, id)
	}
	result := call(themeCommon, "DefSubclassProc", h, m, wp, lp)
	switch m {
	case 0x0085: // WM_NCPAINT
		dc := call(u, "GetWindowDC", h)
		if dc != 0 {
			var area themeRect
			call(u, "GetWindowRect", h, uintptr(unsafe.Pointer(&area)))
			border := uintptr(colorBorder)
			if call(u, "GetFocus") == h {
				border = colorAccent
			}
			themeFrame(dc, themeRect{Right: area.Right - area.Left, Bottom: area.Bottom - area.Top}, border)
			call(u, "ReleaseDC", h, dc)
		}
	case 0x0007, 0x0008: // WM_SETFOCUS, WM_KILLFOCUS
		call(u, "RedrawWindow", h, 0, 0, 0x0401) // RDW_FRAME | RDW_INVALIDATE
	}
	return result
}

func themeSetPanels(h uintptr, panels []themeRect) {
	themePanels[h] = panels
	call(u, "InvalidateRect", h, 0, 0)
}

func themeFill(dc uintptr, area themeRect, color uintptr) {
	call(u, "FillRect", dc, uintptr(unsafe.Pointer(&area)), themeBrush(color))
}

func themeFrame(dc uintptr, area themeRect, color uintptr) {
	call(u, "FrameRect", dc, uintptr(unsafe.Pointer(&area)), themeBrush(color))
}

func themeTextDraw(dc uintptr, text []uint16, area themeRect, color, fontHandle, flags uintptr) {
	if len(text) <= 1 {
		return
	}
	prev := call(g, "SelectObject", dc, fontHandle)
	call(g, "SetBkMode", dc, 1) // TRANSPARENT
	call(g, "SetTextColor", dc, color)
	call(u, "DrawTextW", dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&area)), flags|0x8824) // DT_SINGLELINE | DT_VCENTER | DT_END_ELLIPSIS | DT_NOPREFIX
	call(g, "SelectObject", dc, prev)
}

func themeButtonDraw(d *themeDraw) {
	bg, fg, border := uintptr(colorInput), uintptr(colorText), uintptr(colorBorder)
	role := themeRoleOf(d.window)
	switch role {
	case themePrimary:
		bg, fg, border = colorAccent, colorAccentInk, colorAccent
	case themeAction:
		bg, fg, border = colorTeal, colorAccent, colorTeal
	case themeDanger:
		fg = colorDanger
	}
	if d.state&4 != 0 { // ODS_DISABLED
		bg, fg, border = colorPanel, colorMuted, colorBorder
	} else if d.state&1 != 0 { // ODS_SELECTED
		if role == themePrimary {
			bg = 0xa2bd47
		} else {
			bg = colorTeal
		}
	} else if call(u, "GetPropW", d.window, p("MatrixButtonHover")) != 0 {
		if role == themePrimary {
			bg = 0xd3ed84
		} else {
			bg = colorHover
		}
	}
	themeFill(d.dc, d.area, bg)
	if d.state&0x0010 != 0 { // ODS_FOCUS
		border = colorAccent
		if role == themePrimary {
			border = colorAccentInk
		}
	}
	themeFrame(d.dc, d.area, border)
	count := call(u, "GetWindowTextLengthW", d.window)
	label := make([]uint16, count+1)
	call(u, "GetWindowTextW", d.window, uintptr(unsafe.Pointer(&label[0])), uintptr(len(label)))
	textArea := d.area
	textArea.Left += int32(themeUnits(5))
	textArea.Right -= int32(themeUnits(5))
	f := call(u, "SendMessageW", d.window, 0x0031, 0, 0) // WM_GETFONT
	themeTextDraw(d.dc, label, textArea, fg, f, 1)       // DT_CENTER
}

func themeListDraw(d *themeDraw) {
	bg, fg := uintptr(colorInput), uintptr(colorText)
	if d.state&1 != 0 { // ODS_SELECTED
		bg, fg = colorTeal, colorText
	}
	themeFill(d.dc, d.area, bg)
	if d.index != ^uint32(0) {
		n := call(u, "SendMessageW", d.window, 0x018a, uintptr(d.index), 0) // LB_GETTEXTLEN
		if n != ^uintptr(0) {
			label := make([]uint16, n+1)
			call(u, "SendMessageW", d.window, 0x0189, uintptr(d.index), uintptr(unsafe.Pointer(&label[0]))) // LB_GETTEXT
			area := d.area
			area.Left += int32(themeUnits(9))
			area.Right -= int32(themeUnits(8))
			themeTextDraw(d.dc, label, area, fg, font, 0)
		}
	}
	if d.state&0x0010 != 0 { // ODS_FOCUS
		themeFrame(d.dc, d.area, colorAccent)
	}
}

func paintThemeWindow(h, dc uintptr, dirty themeRect) {
	themeFill(dc, dirty, colorCanvas)
	for _, panel := range themePanels[h] {
		themeFill(dc, panel, colorPanel)
		themeFrame(dc, panel, colorBorder)
	}
	if h == workspaceWindow {
		themeFill(dc, workspaceBrand, colorAccent)
		themeFill(dc, workspaceBottomRule, colorBorder)
	}
}

func themeMessage(h, m, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case 0x0014: // WM_ERASEBKGND
		return 1, true
	case 0x000f: // WM_PAINT
		var paint themePaint
		call(u, "BeginPaint", h, uintptr(unsafe.Pointer(&paint)))
		paintThemeWindow(h, paint.dc, paint.area)
		call(u, "EndPaint", h, uintptr(unsafe.Pointer(&paint)))
		return 0, true
	case 0x0133, 0x0134, 0x0138: // WM_CTLCOLOREDIT, WM_CTLCOLORLISTBOX, WM_CTLCOLORSTATIC
		bg, fg := uintptr(colorCanvas), uintptr(colorText)
		if m != 0x0138 {
			bg = colorInput
		}
		switch themeRoleOf(lp) {
		case themeMuted:
			fg = colorMuted
		case themeAccent:
			fg = colorAccent
		case themePanel, themePanelText, themePanelHeading:
			bg = colorPanel
		case themePanelMuted:
			bg, fg = colorPanel, colorMuted
		case themeInputMuted:
			bg, fg = colorInput, colorMuted
		}
		call(g, "SetTextColor", wp, fg)
		call(g, "SetBkColor", wp, bg)
		return themeBrush(bg), true
	case 0x002b: // WM_DRAWITEM
		d := (*themeDraw)(unsafe.Pointer(lp))
		switch d.kind {
		case 4: // ODT_BUTTON
			themeButtonDraw(d)
		case 2: // ODT_LISTBOX
			themeListDraw(d)
		default:
			return 0, false
		}
		return 1, true
	case 0x002c: // WM_MEASUREITEM
		d := (*themeMeasure)(unsafe.Pointer(lp))
		if d.kind == 2 { // ODT_LISTBOX
			d.height = uint32(themeUnits(27))
			return 1, true
		}
	case 0x0024: // WM_GETMINMAXINFO
		if h == workspaceWindow {
			info := (*themeMinMax)(unsafe.Pointer(lp))
			info.MinTrack = themeOuterSize(h, workspaceMinWidth, workspaceMinHeight)
			return 0, true
		}
	case 0x0005: // WM_SIZE
		if h == workspaceWindow {
			resizeDarkWorkspace()
			return 0, true
		}
	case 0x0082: // WM_NCDESTROY
		delete(themePanels, h)
	}
	return 0, false
}

func themeOuterSize(h uintptr, width, height int) themePoint {
	frame := themeBox(0, 0, themeUnits(width), themeUnits(height))
	style := call(u, "GetWindowLongW", h, 0xfffffff0) // GWL_STYLE
	ex := call(u, "GetWindowLongW", h, 0xffffffec)    // GWL_EXSTYLE
	call(u, "AdjustWindowRectEx", uintptr(unsafe.Pointer(&frame)), style, 0, ex)
	return themePoint{frame.Right - frame.Left, frame.Bottom - frame.Top}
}

type workspaceUI struct {
	brandTitle, accountTitle, accountEmpty, settingsTitle               uintptr
	nameLabel, proxyLabel, offsetLabel, tokenLabel                      uintptr
	queueTitle, queueSelection, queueEmpty                              uintptr
	composeTitle, composeSelection, titleLabel, tagsLabel, captionLabel uintptr
	scheduleTitle, scheduleNote, dateLabel, intervalLabel               uintptr
}

var workspace workspaceUI
var workspaceWindow uintptr
var workspaceBrand, workspaceBottomRule themeRect

func workspaceLabel(id int, text string, role themeRole, align uintptr) uintptr {
	h := ctl(id, "STATIC", text, align|0x0200|0x4000|0x0080, 0, 0, 0, 0) // SS_CENTERIMAGE | SS_ENDELLIPSIS | SS_NOPREFIX
	themeSetRole(h, role)
	return h
}

func workspaceEdit(id int, value string, style uintptr) {
	ctl(id, "EDIT", value, WS_BORDER|WS_TABSTOP|style, 0, 0, 0, 0)
}

func workspaceCue(id int, value string) {
	send(id, 0x1501, 0, p(value)) // EM_SETCUEBANNER
}

func workspaceButton(id int, text string, role themeRole) {
	themeSetRole(ctl(id, "BUTTON", text, WS_TABSTOP, 0, 0, 0, 0), role)
}

func sizeDarkWorkspace(h uintptr) {
	work := themeWorkArea()
	target := themeOuterSize(h, 1200, 754)
	workWidth, workHeight := work.Right-work.Left, work.Bottom-work.Top
	width, height := min(target.X, workWidth-24), min(target.Y, workHeight-20)
	x, y := work.Left+(workWidth-width)/2, work.Top+(workHeight-height)/2
	call(u, "SetWindowPos", h, 0, uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x0014)
}

func setupDarkWorkspace() {
	themeWindow(hwnd)
	sizeDarkWorkspace(hwnd)
	workspaceWindow = hwnd
	workspace.brandTitle = workspaceLabel(0, "TikTok Matrix", themeTitle, 0)
	workspaceLabel(workspaceAccountName, "尚未选择账号", themeHeading, 2)
	workspaceLabel(workspaceSession, "请先选择账号", themeMuted, 2)

	workspace.accountTitle = workspaceLabel(0, "账号", themePanelHeading, 0)
	ctl(accList, "LISTBOX", "", WS_BORDER|WS_VSCROLL|WS_TABSTOP|1, 0, 0, 0, 0)
	workspace.accountEmpty = workspaceLabel(0, "输入账号备注后，点击新增", themeInputMuted, 1)
	workspaceButton(110, "新增", themeText)
	workspaceButton(111, "保存", themeText)
	workspaceButton(112, "删除", themeDanger)
	workspaceButton(114, "扫码登录", themePrimary)
	workspaceButton(117, "打开 Studio", themeText)

	workspace.settingsTitle = workspaceLabel(0, "账号设置", themePanelHeading, 0)
	workspace.nameLabel = workspaceLabel(0, "账号备注", themePanelMuted, 0)
	workspace.offsetLabel = workspaceLabel(0, "UTC 偏移", themePanelMuted, 0)
	workspaceEdit(nameEdit, "", 0x80) // ES_AUTOHSCROLL
	workspaceEdit(offsetEdit, "+08:00", 0x80)
	workspace.proxyLabel = workspaceLabel(0, "手工代理 URL", themePanelMuted, 0)
	workspaceEdit(proxyEdit, "", 0x80|0x20) // ES_PASSWORD
	workspaceCue(proxyEdit, "留空直连 · HTTP(S) / SOCKS5")
	workspaceButton(113, "代理检测", themeText)
	workspaceButton(116, "订阅与节点", themeText)
	workspace.tokenLabel = workspaceLabel(0, "官方 API 令牌（临时）", themePanelMuted, 0)
	workspaceEdit(tokenEdit, "", 0x80|0x20)
	workspaceButton(115, "读取作品", themeText)

	workspace.queueTitle = workspaceLabel(0, "视频队列", themePanelHeading, 0)
	workspace.queueSelection = workspaceLabel(0, "Ctrl / Shift 多选", themePanelMuted, 2)
	workspaceButton(210, "导入视频", themeAction)
	workspaceButton(211, "全选", themeText)
	workspaceButton(212, "删除所选", themeDanger)
	workspaceButton(213, "打开素材", themeText)
	workspaceButton(214, "复制文案", themeText)
	workspaceButton(215, "导出 CSV", themeText)
	workspaceButton(216, "导入文案 CSV", themeText)
	ctl(videoList, "LISTBOX", "", WS_BORDER|WS_VSCROLL|WS_HSCROLL|WS_TABSTOP|1|0x800, 0, 0, 0, 0)
	send(videoList, 0x0194, uintptr(themeUnits(1800)), 0) // LB_SETHORIZONTALEXTENT
	workspace.queueEmpty = workspaceLabel(0, "选择账号后导入视频", themeInputMuted, 1)

	workspace.composeTitle = workspaceLabel(0, "发布文案", themePanelHeading, 0)
	workspace.composeSelection = workspaceLabel(0, "应用到选中视频", themePanelMuted, 2)
	workspace.titleLabel = workspaceLabel(0, "标题 / 内部备注", themePanelMuted, 0)
	workspace.tagsLabel = workspaceLabel(0, "Hashtag", themePanelMuted, 0)
	workspaceEdit(titleEdit, "", 0x80)
	workspaceEdit(tagsEdit, "", 0x80)
	workspaceCue(tagsEdit, "例如 #话题")
	workspace.captionLabel = workspaceLabel(0, "正文", themePanelMuted, 0)
	workspaceEdit(capEdit, "", WS_VSCROLL|4|0x40|0x1000) // ES_MULTILINE | ES_AUTOVSCROLL | ES_WANTRETURN
	workspaceButton(217, "批量覆盖", themeText)
	workspaceButton(218, "批量追加", themeText)
	workspaceButton(219, "标记已提交", themeText)
	workspaceButton(220, "标记已发布", themeText)
	workspaceButton(221, "打开发布入口", themeAction)

	workspace.scheduleTitle = workspaceLabel(0, "排期", themePanelHeading, 0)
	workspace.scheduleNote = workspaceLabel(0, "排期与发布标记仅保存在本地", themePanelMuted, 2)
	workspace.dateLabel = workspaceLabel(0, "开始时间（账号当地）", themePanelMuted, 0)
	workspace.intervalLabel = workspaceLabel(0, "间隔（分钟）", themePanelMuted, 0)
	workspaceEdit(dateEdit, time.Now().Format("2006-01-02 15:04"), 0x80)
	workspaceEdit(intervalEdit, "120", 0x80)
	workspaceButton(222, "批量排期", themeAction)
	workspaceButton(223, "重置状态", themeText)
	workspaceLabel(statusText, "就绪", themeMuted, 0)

	resizeDarkWorkspace()
	refreshAcc()
	syncDarkWorkspaceEmpty()
	call(u, "SetFocus", controls[accList])
}

func workspaceRect(x, y, width, height int) themeRect {
	return themeBox(themeUnits(x), themeUnits(y), themeUnits(width), themeUnits(height))
}

func moveWorkspace(h uintptr, x, y, width, height int) {
	call(u, "SetWindowPos", h, 0, uintptr(themeUnits(x)), uintptr(themeUnits(y)), uintptr(themeUnits(width)), uintptr(themeUnits(height)), 0x0014) // SWP_NOACTIVATE | SWP_NOZORDER
}

func placeWorkspace(id, x, y, width, height int) {
	moveWorkspace(controls[id], x, y, width, height)
}

type workspaceAction struct{ id, width int }

func placeWorkspaceActions(actions []workspaceAction, x, y, gap int) {
	for _, action := range actions {
		placeWorkspace(action.id, x, y, action.width, 30)
		x += action.width + gap
	}
}

func layoutWorkspaceSidebar(x, y, width, height int) {
	const inset = 14
	x += inset
	width -= 2 * inset
	listHeight := min(208, max(78, height-422))
	listY := y + 42
	belowList := listY + listHeight
	moveWorkspace(workspace.accountTitle, x, y+12, width, 23)
	placeWorkspace(accList, x, listY, width, listHeight)
	moveWorkspace(workspace.accountEmpty, x+5, listY+(listHeight-22)/2, width-10, 22)

	third := (width - 12) / 3
	placeWorkspaceActions([]workspaceAction{{110, third}, {111, third}, {112, width - 2*third - 12}}, x, belowList+8, 6)
	placeWorkspace(114, x, belowList+47, width, 33)
	half := (width - 6) / 2
	placeWorkspaceActions([]workspaceAction{{117, half}, {118, width - half - 6}}, x, belowList+87, 6)

	moveWorkspace(workspace.settingsTitle, x, belowList+129, width, 24)
	nameWidth := width - 87
	moveWorkspace(workspace.nameLabel, x, belowList+158, nameWidth, 20)
	moveWorkspace(workspace.offsetLabel, x+nameWidth+8, belowList+158, 79, 20)
	placeWorkspace(nameEdit, x, belowList+181, nameWidth, 29)
	placeWorkspace(offsetEdit, x+nameWidth+8, belowList+181, 79, 29)
	moveWorkspace(workspace.proxyLabel, x, belowList+216, width, 20)
	placeWorkspace(proxyEdit, x, belowList+238, width, 29)
	placeWorkspaceActions([]workspaceAction{{113, half}, {116, width - half - 6}}, x, belowList+274, 6)
	moveWorkspace(workspace.tokenLabel, x, belowList+311, width, 20)
	placeWorkspace(tokenEdit, x, belowList+333, width-90, 30)
	placeWorkspace(115, x+width-84, belowList+333, 84, 30)
}

func layoutWorkspaceQueue(x, y, width, height int) {
	x += 14
	width -= 28
	moveWorkspace(workspace.queueTitle, x, y+12, 150, 23)
	moveWorkspace(workspace.queueSelection, x+width-160, y+12, 160, 23)
	placeWorkspaceActions([]workspaceAction{{210, 85}, {211, 50}, {212, 76}, {213, 76}, {214, 76}}, x, y+42, 6)
	placeWorkspaceActions([]workspaceAction{{215, 82}, {216, 104}}, x+width-192, y+42, 6)
	placeWorkspace(videoList, x, y+81, width, height-95)
	moveWorkspace(workspace.queueEmpty, x+12, y+81+(height-117)/2, width-24, 22)
}

func layoutWorkspaceCompose(x, y, width int) {
	x += 14
	width -= 28
	moveWorkspace(workspace.composeTitle, x, y+11, 160, 24)
	moveWorkspace(workspace.composeSelection, x+width-160, y+11, 160, 24)
	tagsWidth := width / 3
	moveWorkspace(workspace.titleLabel, x, y+41, width-tagsWidth-8, 20)
	moveWorkspace(workspace.tagsLabel, x+width-tagsWidth, y+41, tagsWidth, 20)
	placeWorkspace(titleEdit, x, y+62, width-tagsWidth-8, 29)
	placeWorkspace(tagsEdit, x+width-tagsWidth, y+62, tagsWidth, 29)
	moveWorkspace(workspace.captionLabel, x, y+95, width, 19)
	placeWorkspace(capEdit, x, y+116, width, 42)
	placeWorkspaceActions([]workspaceAction{{217, 90}, {218, 90}}, x, y+166, 6)
	placeWorkspaceActions([]workspaceAction{{219, 90}, {220, 90}, {221, 106}}, x+width-298, y+166, 6)
}

func layoutWorkspaceSchedule(x, y, width int) {
	x += 14
	width -= 28
	moveWorkspace(workspace.scheduleTitle, x, y+9, 130, 24)
	moveWorkspace(workspace.scheduleNote, x+width-280, y+9, 280, 24)
	moveWorkspace(workspace.dateLabel, x, y+35, 184, 20)
	moveWorkspace(workspace.intervalLabel, x+192, y+35, 105, 20)
	placeWorkspace(dateEdit, x, y+57, 184, 30)
	placeWorkspace(intervalEdit, x+192, y+57, 90, 30)
	placeWorkspaceActions([]workspaceAction{{222, 100}, {223, 93}}, x+width-199, y+57, 6)
}

func resizeDarkWorkspace() {
	var area themeRect
	call(u, "GetClientRect", workspaceWindow, uintptr(unsafe.Pointer(&area)))
	if area.Right == 0 || area.Bottom == 0 {
		return
	}
	width := max(workspaceMinWidth, int(area.Right)*96/themeScale)
	height := max(workspaceMinHeight, int(area.Bottom)*96/themeScale)
	const margin, gap, top = 20, 12, 69
	const composeHeight, scheduleHeight = 210, 100
	sideWidth := min(310, max(244, width/4))
	panelHeight := height - top - 34
	rightX := margin + sideWidth + gap
	rightWidth := width - rightX - margin
	queueHeight := panelHeight - composeHeight - scheduleHeight - 2*gap
	composeY := top + queueHeight + gap
	scheduleY := composeY + composeHeight + gap

	workspaceBrand = workspaceRect(margin, 19, 3, 26)
	workspaceBottomRule = workspaceRect(margin, height-30, width-2*margin, 1)
	moveWorkspace(workspace.brandTitle, margin+12, 11, 340, 40)
	placeWorkspace(workspaceAccountName, width-margin-300, 10, 300, 26)
	placeWorkspace(workspaceSession, width-margin-300, 35, 300, 22)
	placeWorkspace(statusText, margin, height-25, width-2*margin, 21)

	layoutWorkspaceSidebar(margin, top, sideWidth, panelHeight)
	layoutWorkspaceQueue(rightX, top, rightWidth, queueHeight)
	layoutWorkspaceCompose(rightX, composeY, rightWidth)
	layoutWorkspaceSchedule(rightX, scheduleY, rightWidth)
	themeSetPanels(workspaceWindow, []themeRect{
		workspaceRect(margin, top, sideWidth, panelHeight),
		workspaceRect(rightX, top, rightWidth, queueHeight),
		workspaceRect(rightX, composeY, rightWidth, composeHeight),
		workspaceRect(rightX, scheduleY, rightWidth, scheduleHeight),
	})
}

func syncDarkWorkspaceEmpty() {
	if workspace.queueEmpty == 0 {
		return
	}
	selected := ai >= 0 && ai < len(state.Accounts)
	text := "选择账号后导入视频"
	if selected {
		text = "队列为空，点击「导入视频」添加素材"
	}
	call(u, "SetWindowTextW", workspace.queueEmpty, p(text))
	for _, hint := range []struct {
		window uintptr
		list   int
	}{{workspace.accountEmpty, accList}, {workspace.queueEmpty, videoList}} {
		show := uintptr(0)
		if send(hint.list, 0x018b, 0, 0) == 0 { // LB_GETCOUNT
			show = 5                                                    // SW_SHOW
			call(u, "SetWindowPos", hint.window, 0, 0, 0, 0, 0, 0x0013) // Raise over the empty list without moving it.
		}
		call(u, "ShowWindow", hint.window, show)
	}
}
