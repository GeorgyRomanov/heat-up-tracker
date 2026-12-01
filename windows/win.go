//go:build windows

package main

import (
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")

	pRegisterClassExW              = user32.NewProc("RegisterClassExW")
	pCreateWindowExW               = user32.NewProc("CreateWindowExW")
	pDefWindowProcW                = user32.NewProc("DefWindowProcW")
	pGetMessageW                   = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessageW              = user32.NewProc("DispatchMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pSetWindowPos                  = user32.NewProc("SetWindowPos")
	pGetClientRect                 = user32.NewProc("GetClientRect")
	pGetWindowRect                 = user32.NewProc("GetWindowRect")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pReleaseCapture                = user32.NewProc("ReleaseCapture")
	pIsZoomed                      = user32.NewProc("IsZoomed")
	pIsIconic                      = user32.NewProc("IsIconic")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pLoadCursorW                   = user32.NewProc("LoadCursorW")
	pLoadImageW                    = user32.NewProc("LoadImageW")
	pGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	pMonitorFromWindow             = user32.NewProc("MonitorFromWindow")
	pMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	pGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetTimer                      = user32.NewProc("SetTimer")
	pKillTimer                     = user32.NewProc("KillTimer")
	pFindWindowW                   = user32.NewProc("FindWindowW")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pMessageBoxW                   = user32.NewProc("MessageBoxW")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pAllowSetForegroundWindow      = user32.NewProc("AllowSetForegroundWindow")
	pIsWindow                      = user32.NewProc("IsWindow")

	pGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW              = kernel32.NewProc("CreateMutexW")
	pLoadLibraryExW            = kernel32.NewProc("LoadLibraryExW")
	pGetUserDefaultUILanguage  = kernel32.NewProc("GetUserDefaultUILanguage")

	pCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	pCoUninitialize   = ole32.NewProc("CoUninitialize")
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")
	pCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")

	pShellExecuteW                = shell32.NewProc("ShellExecuteW")
	pSHGetKnownFolderPath         = shell32.NewProc("SHGetKnownFolderPath")
	pSHCreateItemFromParsingName  = shell32.NewProc("SHCreateItemFromParsingName")

	pRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	pRegDeleteTreeW  = advapi32.NewProc("RegDeleteTreeW")
	pRegDeleteKeyW   = advapi32.NewProc("RegDeleteKeyW")
	pRegCloseKey     = advapi32.NewProc("RegCloseKey")

	pDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	pDwmSetWindowAttribute        = dwmapi.NewProc("DwmSetWindowAttribute")

	pGetStockObject = gdi32.NewProc("GetStockObject")
)

const (
	wmDestroy        = 0x0002
	wmMove           = 0x0003
	wmSize           = 0x0005
	wmActivate       = 0x0006
	wmSetFocus       = 0x0007
	wmClose          = 0x0010
	wmGetMinMaxInfo  = 0x0024
	wmNcCalcSize     = 0x0083
	wmNcLButtonDown  = 0x00A1
	wmTimer          = 0x0113
	wmDpiChanged     = 0x02E0
	wmAppRun         = 0x8000 + 7
	htCaption        = 2
	swHide           = 0
	swShow           = 5
	swMinimize       = 6
	swMaximize       = 3
	swRestore        = 9
	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoZorder      = 0x0004
	swpNoActivate    = 0x0010
	swpFrameChanged  = 0x0020
	wsPopup          = 0x80000000
	wsCaption        = 0x00C00000
	wsSysMenu        = 0x00080000
	wsThickFrame     = 0x00040000
	wsMinimizeBox    = 0x00020000
	wsMaximizeBox    = 0x00010000
	sizeMinimized    = 1
	sizeMaximized    = 2
	mbOK             = 0x0
	mbYesNo          = 0x4
	mbIconError      = 0x10
	mbIconQuestion   = 0x20
	mbIconInfo       = 0x40
	idYes            = 6
	hkcu             = 0x80000001
	keyWrite         = 0x20006
	regSZ            = 1
	regDWORD         = 4
)

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }

func (r rect) w() int32 { return r.R - r.L }
func (r rect) h() int32 { return r.B - r.T }

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	priv    uint32
}

type monitorInfo struct {
	cbSize    uint32
	rcMonitor rect
	rcWork    rect
	dwFlags   uint32
}

type minMaxInfo struct {
	ptReserved, ptMaxSize, ptMaxPosition, ptMinTrackSize, ptMaxTrackSize point
}

type ncCalcSizeParams struct {
	rgrc  [3]rect
	lppos uintptr
}

type margins struct{ L, R, T, B int32 }

type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func guid(s string) *GUID {
	s = strings.Trim(s, "{}")
	p := func(a string, bits int) uint64 { v, _ := strconv.ParseUint(a, 16, bits); return v }
	g := &GUID{Data1: uint32(p(s[0:8], 32)), Data2: uint16(p(s[9:13], 16)), Data3: uint16(p(s[14:18], 16))}
	rest := s[19:23] + s[24:36]
	for i := 0; i < 8; i++ {
		g.Data4[i] = byte(p(rest[i*2:i*2+2], 8))
	}
	return g
}

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func up(s string) uintptr  { return uintptr(unsafe.Pointer(u16(s))) }

func wstr(p uintptr) string {
	if p == 0 {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Pointer(p + uintptr(n)*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), n))
}

func comCall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

func comQI(obj uintptr, iid *GUID) uintptr {
	var out uintptr
	if comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out))) != 0 {
		return 0
	}
	return out
}

func coCreate(clsid, iid string) uintptr {
	var out uintptr
	r, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(guid(clsid))), 0, 1, uintptr(unsafe.Pointer(guid(iid))), uintptr(unsafe.Pointer(&out)))
	if r != 0 {
		return 0
	}
	return out
}

func knownFolder(id string) string {
	var p uintptr
	r, _, _ := pSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(guid(id))), 0, 0, uintptr(unsafe.Pointer(&p)))
	if r != 0 {
		return ""
	}
	s := wstr(p)
	pCoTaskMemFree.Call(p)
	return s
}

const (
	fidLocalAppData     = "F1B32785-6FBA-4FCF-9D55-7B8E7F157091"
	fidRoamingAppData   = "3EB685DB-65F9-4CF6-A03A-E3EF65729F3D"
	fidUserProgramFiles = "5CD7AEE2-2219-4A67-B85D-6C9CE15660CB"
	fidPrograms         = "A77F5D77-2E2B-44C3-A6A2-ABA601054A51"
	fidDesktop          = "B4BFCC3A-DB2C-424C-B029-7FE99A87C641"
)

func msgBox(text, title string, flags uintptr) uintptr {
	r, _, _ := pMessageBoxW.Call(hwnd, up(text), up(title), flags)
	return r
}

func isZoomed(h uintptr) bool { r, _, _ := pIsZoomed.Call(h); return r != 0 }
func isIconic(h uintptr) bool { r, _, _ := pIsIconic.Call(h); return r != 0 }

func monInfo(h uintptr) (monitorInfo, bool) {
	m, _, _ := pMonitorFromWindow.Call(h, 2)
	mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	r, _, _ := pGetMonitorInfoW.Call(m, uintptr(unsafe.Pointer(&mi)))
	return mi, r != 0
}

func monAt(x, y int32, fallback bool) (monitorInfo, bool) {
	flag := uintptr(0)
	if fallback {
		flag = 1
	}
	m, _, _ := pMonitorFromPoint.Call(uintptr(uint32(x))|uintptr(uint32(y))<<32, flag)
	if m == 0 {
		return monitorInfo{}, false
	}
	mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	r, _, _ := pGetMonitorInfoW.Call(m, uintptr(unsafe.Pointer(&mi)))
	return mi, r != 0
}

func shellOpen(target string) {
	pShellExecuteW.Call(0, up("open"), up(target), 0, 0, swShow)
}

func setWinPos(h uintptr, x, y, w, ht int32, flags uintptr) {
	pSetWindowPos.Call(h, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(ht), flags|swpNoZorder|swpNoActivate)
}
