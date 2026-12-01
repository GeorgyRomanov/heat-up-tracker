//go:build windows

package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	version    = "1.0.0"
	appClass   = "HeatUpWnd"
	setupClass = "HeatUpSetupWnd"
	appName    = "Heat Up"
)

//go:embed assets/app.html
var appHTML []byte

//go:embed assets/setup.html
var setupHTML string

//go:embed assets/icon.ico
var iconICO []byte

var (
	hwnd     uintptr
	wvMain   *webview
	mode     string
	lang     = "en"
	uiLang   = "en" // language the pages start in: English unless the user picked one
	exePath  string
	localDir string // %LOCALAPPDATA%\Heat Up
	roamDir  string // %APPDATA%\Heat Up
	dpi      uint32 = 96
	shown    bool
	lastMax  bool
	demo     bool
	minW     int32 = 480
	minH     int32 = 360

	qmu   sync.Mutex
	queue []func()
)

func init() { runtime.LockOSThread() }

func logf(f string, a ...any) {
	if localDir == "" {
		return
	}
	p := filepath.Join(localDir, "log.txt")
	if st, err := os.Stat(p); err == nil && st.Size() > 256<<10 {
		os.Remove(p)
	}
	fh, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	fmt.Fprintf(fh, "%s [%s] %s\r\n", time.Now().Format("2006-01-02 15:04:05"), mode, fmt.Sprintf(f, a...))
	fh.Close()
}

func tr(ru, en string) string {
	if lang == "ru" {
		return ru
	}
	return en
}

func fatal(msg string) {
	logf("fatal: %s", msg)
	msgBox(tr("Не удалось запустить Heat Up.\n\n", "Heat Up could not start.\n\n")+msg, appName, mbOK|mbIconError)
	os.Exit(1)
}

func sysLang() string {
	r, _, _ := pGetUserDefaultUILanguage.Call()
	switch r & 0x3ff {
	case 0x19, 0x22, 0x23:
		return "ru"
	}
	return "en"
}

func main() {
	exePath, _ = os.Executable()
	lang = sysLang()
	localDir = filepath.Join(knownFolder(fidLocalAppData), appName)
	roamDir = filepath.Join(knownFolder(fidRoamingAppData), appName)
	os.MkdirAll(localDir, 0755)
	if b, err := os.ReadFile(filepath.Join(roamDir, "lang")); err == nil && (string(b) == "ru" || string(b) == "en") {
		lang = string(b)
		uiLang = lang
	}
	mode = detectMode()
	pSetProcessDpiAwarenessContext.Call(^uintptr(3))
	pCoInitializeEx.Call(0, 2)
	logf("start %s v%s exe=%s", mode, version, exePath)
	switch mode {
	case "uninstall":
		runUninstall()
	case "setup":
		runSetup()
	default:
		runApp()
	}
}

func detectMode() string {
	for _, a := range os.Args[1:] {
		switch strings.ToLower(a) {
		case "--uninstall", "/uninstall":
			return "uninstall"
		case "--demo":
			demo = true
			return "setup"
		case "--setup":
			return "setup"
		case "--app":
			return "app"
		}
	}
	b := strings.ToLower(filepath.Base(exePath))
	if strings.Contains(b, "demo") {
		demo = true
		return "setup"
	}
	if strings.Contains(b, "setup") || strings.Contains(b, "install") {
		return "setup"
	}
	return "app"
}

/* ---------------- UI-thread queue ---------------- */

func onUI(f func()) {
	qmu.Lock()
	queue = append(queue, f)
	qmu.Unlock()
	pPostMessageW.Call(hwnd, wmAppRun, 0, 0)
}

func drain() {
	qmu.Lock()
	q := queue
	queue = nil
	qmu.Unlock()
	for _, f := range q {
		f()
	}
}

func send(m map[string]any) {
	b, _ := json.Marshal(m)
	s := string(b)
	onUI(func() { wvMain.post(s) })
}

/* ---------------- window ---------------- */

func scale(v float64) int32 { return int32(math.Round(v * float64(dpi) / 96)) }

func createWindow(class string, wDip, hDip float64) {
	hInst, _, _ := pGetModuleHandleW.Call(0)
	cx, _, _ := pGetSystemMetrics.Call(11)
	sx, _, _ := pGetSystemMetrics.Call(49)
	icon, _, _ := pLoadImageW.Call(hInst, 1, 1, cx, cx, 0)
	iconSm, _, _ := pLoadImageW.Call(hInst, 1, 1, sx, sx, 0)
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	brush, _, _ := pGetStockObject.Call(4)
	wc := wndClassEx{
		style:         0x3,
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hIcon:         icon,
		hCursor:       cur,
		hbrBackground: brush,
		lpszClassName: u16(class),
		hIconSm:       iconSm,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	keep = append(keep, &wc)
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if d, _, _ := pGetDpiForSystem.Call(); d != 0 {
		dpi = uint32(d)
	}
	mi, _ := monAt(0, 0, true)
	w, h := scale(wDip), scale(hDip)
	if h > mi.rcWork.h() {
		h = mi.rcWork.h()
	}
	x := mi.rcWork.L + (mi.rcWork.w()-w)/2
	y := mi.rcWork.T + (mi.rcWork.h()-h)/2
	style := uintptr(wsPopup | wsThickFrame | wsCaption | wsSysMenu | wsMaximizeBox | wsMinimizeBox)
	hwnd, _, _ = pCreateWindowExW.Call(0, up(class), up(appName), style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, hInst, 0)
	if hwnd == 0 {
		fatal("CreateWindowEx failed")
	}
	if d, _, _ := pGetDpiForWindow.Call(hwnd); d != 0 {
		dpi = uint32(d)
	}
	m := margins{1, 1, 1, 1}
	pDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&m)))
	dark := int32(1)
	pDwmSetWindowAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	pSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpFrameChanged|swpNoMove|swpNoSize|swpNoZorder|swpNoActivate)
	pSetTimer.Call(hwnd, 2, 3000, 0) // show even if the page never asks
}

func showNow() {
	if shown {
		return
	}
	shown = true
	pKillTimer.Call(hwnd, 2)
	pShowWindow.Call(hwnd, swShow)
	pSetForegroundWindow.Call(hwnd)
	wvMain.focus()
}

func loop() {
	var m winMsg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func postState() {
	if wvMain == nil || !wvMain.ready {
		return
	}
	b, _ := json.Marshal(map[string]any{"t": "state", "max": isZoomed(hwnd), "dpi": dpi})
	wvMain.post(string(b))
}

func wndProc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmNcCalcSize:
		if wp == 1 {
			if isZoomed(h) {
				p := (*ncCalcSizeParams)(unsafe.Pointer(lp))
				if mi, ok := monInfo(h); ok {
					p.rgrc[0] = mi.rcWork
				}
			}
			return 0
		}
	case wmGetMinMaxInfo:
		mm := (*minMaxInfo)(unsafe.Pointer(lp))
		mm.ptMinTrackSize = point{scale(float64(minW)), scale(float64(minH))}
		return 0
	case wmSize:
		if wp == sizeMinimized {
			wvMain.visible(false)
		} else {
			wvMain.visible(true)
			wvMain.resize()
			if mx := wp == sizeMaximized; mx != lastMax {
				lastMax = mx
				postState()
			}
		}
		return 0
	case wmMove:
		wvMain.moved()
	case wmActivate:
		if wp&0xffff != 0 {
			wvMain.focus()
		}
	case wmSetFocus:
		wvMain.focus()
	case wmDpiChanged:
		dpi = uint32(wp >> 16 & 0xffff)
		r := (*rect)(unsafe.Pointer(lp))
		setWinPos(h, r.L, r.T, r.w(), r.h(), 0)
		postState()
		return 0
	case wmTimer:
		if wp == 1 {
			animStep()
		} else if wp == 2 {
			showNow()
		}
		return 0
	case wmAppRun:
		drain()
		return 0
	case wmClose:
		if mode == "app" {
			saveWindowPos()
		}
		pDestroyWindow.Call(h)
		return 0
	case wmDestroy:
		wvMain.close()
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(h, msg, wp, lp)
	return r
}

/* ---------------- auto height ---------------- */

var an struct {
	t0             time.Time
	x, y0, y1, w   int32
	h0, h1         int32
	on             bool
}

func fitWindow(wDip, hDip float64, animate bool) {
	if hwnd == 0 || isIconic(hwnd) {
		return
	}
	if isZoomed(hwnd) {
		showNow()
		return
	}
	w, h := scale(wDip), scale(hDip)
	var cur rect
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&cur)))
	if !shown {
		x, y := cur.L, cur.T
		var mi monitorInfo
		ok := false
		if p, ok2 := loadWindowPos(); ok2 && mode == "app" {
			mi, ok = monAt(p.X+20, p.Y+20, false)
			x, y = p.X, p.Y
		}
		if !ok {
			mi, _ = monInfo(hwnd)
			if h > mi.rcWork.h() {
				h = mi.rcWork.h()
			}
			x = mi.rcWork.L + (mi.rcWork.w()-w)/2
			y = mi.rcWork.T + (mi.rcWork.h()-h)/2
		}
		if h > mi.rcWork.h() {
			h = mi.rcWork.h()
		}
		if w > mi.rcWork.w() {
			w = mi.rcWork.w()
		}
		if y+h > mi.rcWork.B {
			y = mi.rcWork.B - h
		}
		if y < mi.rcWork.T {
			y = mi.rcWork.T
		}
		if x+w > mi.rcWork.R {
			x = mi.rcWork.R - w
		}
		if x < mi.rcWork.L {
			x = mi.rcWork.L
		}
		setWinPos(hwnd, x, y, w, h, 0)
		showNow()
		return
	}
	mi, _ := monInfo(hwnd)
	if h > mi.rcWork.h() {
		h = mi.rcWork.h()
	}
	if w > mi.rcWork.w() {
		w = mi.rcWork.w()
	}
	y1 := cur.T
	if y1+h > mi.rcWork.B {
		y1 = mi.rcWork.B - h
	}
	if y1 < mi.rcWork.T {
		y1 = mi.rcWork.T
	}
	if !animate || (abs32(cur.h()-h) <= 2 && cur.w() == w && y1 == cur.T) {
		setWinPos(hwnd, cur.L, y1, w, h, 0)
		return
	}
	an.t0, an.x, an.w, an.y0, an.y1, an.h0, an.h1, an.on = time.Now(), cur.L, w, cur.T, y1, cur.h(), h, true
	pSetTimer.Call(hwnd, 1, 8, 0)
	animStep()
}

func animStep() {
	if !an.on {
		pKillTimer.Call(hwnd, 1)
		return
	}
	k := float64(time.Since(an.t0)) / float64(360*time.Millisecond)
	if k >= 1 {
		k = 1
	}
	e := 1 - math.Pow(1-k, 3)
	hh := an.h0 + int32(math.Round(float64(an.h1-an.h0)*e))
	yy := an.y0 + int32(math.Round(float64(an.y1-an.y0)*e))
	setWinPos(hwnd, an.x, yy, an.w, hh, 0)
	if k >= 1 {
		an.on = false
		pKillTimer.Call(hwnd, 1)
	}
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func saveWindowPos() {
	if isZoomed(hwnd) || isIconic(hwnd) {
		return
	}
	var r rect
	pGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	b, _ := json.Marshal(point{r.L, r.T})
	os.MkdirAll(roamDir, 0755)
	os.WriteFile(filepath.Join(roamDir, "window.json"), b, 0644)
}

func loadWindowPos() (point, bool) {
	b, err := os.ReadFile(filepath.Join(roamDir, "window.json"))
	if err != nil {
		return point{}, false
	}
	var p point
	if json.Unmarshal(b, &p) != nil {
		return point{}, false
	}
	return p, true
}

/* ---------------- messages from the page ---------------- */

type pageMsg struct {
	T       string  `json:"t"`
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	Anim    bool    `json:"anim"`
	Data    string  `json:"data"`
	Name    string  `json:"name"`
	Path    string  `json:"path"`
	Desktop bool    `json:"desktop"`
	Lang    string  `json:"lang"`
}

func onMessage(s string) {
	var m pageMsg
	if json.Unmarshal([]byte(s), &m) != nil {
		return
	}
	switch m.T {
	case "drag":
		var p point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		pReleaseCapture.Call()
		pPostMessageW.Call(hwnd, wmNcLButtonDown, htCaption, uintptr(uint16(p.X))|uintptr(uint16(p.Y))<<16)
	case "min":
		pShowWindow.Call(hwnd, swMinimize)
	case "max":
		if isZoomed(hwnd) {
			pShowWindow.Call(hwnd, swRestore)
		} else {
			pShowWindow.Call(hwnd, swMaximize)
		}
	case "close":
		pPostMessageW.Call(hwnd, wmClose, 0, 0)
	case "fit":
		if m.W > 0 && m.H > 0 {
			fitWindow(m.W, m.H, m.Anim && shown)
		}
	case "lang":
		if m.Lang == "ru" || m.Lang == "en" {
			lang = m.Lang
			os.MkdirAll(roamDir, 0755)
			os.WriteFile(filepath.Join(roamDir, "lang"), []byte(lang), 0644)
		}
	case "save":
		saveData(m.Data)
	case "export":
		data, name := m.Data, m.Name
		onUI(func() {
			p, ok := saveDialog(name)
			if !ok {
				return
			}
			err := os.WriteFile(p, []byte(data), 0644)
			if err != nil {
				logf("export: %v", err)
			}
			send(map[string]any{"t": "exported", "ok": err == nil, "path": p})
		})
	case "browse":
		start := m.Path
		onUI(func() {
			if p, ok := folderDialog(start); ok {
				send(map[string]any{"t": "path", "path": p})
			}
		})
	case "install":
		if !demo {
			go doInstall(m.Path, m.Desktop)
		}
	case "launch":
		if !demo {
			launchInstalled(m.Path)
		}
	case "open":
		if strings.HasPrefix(m.Path, "https://") {
			shellOpen(m.Path)
		}
	}
}

/* ---------------- app ---------------- */

var savedOnce bool

func saveData(s string) {
	if !json.Valid([]byte(s)) {
		return
	}
	os.MkdirAll(roamDir, 0755)
	p := filepath.Join(roamDir, "data.json")
	if !savedOnce {
		savedOnce = true
		if old, err := os.ReadFile(p); err == nil && len(old) > 0 {
			os.WriteFile(filepath.Join(roamDir, "data.bak.json"), old, 0644)
		}
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(s), 0644); err != nil {
		logf("save: %v", err)
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		logf("save rename: %v", err)
	}
}

func fileURL(p string) string {
	return (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(p)}).String()
}

func runApp() {
	_, _, err := pCreateMutexW.Call(0, 0, up(`Local\HeatUp.App`))
	if en, ok := err.(syscall.Errno); ok && en == 183 {
		if h, _, _ := pFindWindowW.Call(up(appClass), 0); h != 0 {
			if isIconic(h) {
				pShowWindow.Call(h, swRestore)
			}
			pSetForegroundWindow.Call(h)
		}
		return
	}
	pageDir := filepath.Join(localDir, "app")
	os.MkdirAll(pageDir, 0755)
	page := filepath.Join(pageDir, "index.html")
	if old, err := os.ReadFile(page); err != nil || string(old) != string(appHTML) {
		if err := os.WriteFile(page, appHTML, 0644); err != nil {
			fatal(err.Error())
		}
	}
	var data any
	if b, err := os.ReadFile(filepath.Join(roamDir, "data.json")); err == nil && json.Valid(b) {
		data = string(b)
	}
	init, _ := json.Marshal(map[string]any{"mode": "app", "lang": uiLang, "version": version, "data": data})
	minW, minH = 640, 480
	createWindow(appClass, 1260, 860)
	err = startWebView(filepath.Join(localDir, "WebView2"), "window.HU_HOST="+string(init)+";", onMessage, func(w *webview) {
		w.navigate(fileURL(page))
	})
	if err != nil {
		noRuntime(err)
		return
	}
	loop()
}

func noRuntime(err error) {
	logf("webview2: %v", err)
	t := tr("Для работы Heat Up нужен компонент Microsoft Edge WebView2 (он есть в Windows 11 и почти во всех Windows 10).\n\nОткрыть страницу загрузки?",
		"Heat Up needs the Microsoft Edge WebView2 Runtime (it ships with Windows 11 and most Windows 10 PCs).\n\nOpen the download page?")
	if msgBox(t+"\n\n"+err.Error(), appName, mbYesNo|mbIconError) == idYes {
		shellOpen("https://go.microsoft.com/fwlink/p/?LinkId=2124703")
	}
}
