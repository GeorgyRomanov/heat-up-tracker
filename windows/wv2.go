//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Minimal WebView2 binding over raw COM, standard library only.

type comHandler struct {
	vtbl *[4]uintptr
	fn   func(a, b uintptr) uintptr
}

var (
	keep     []any
	cbQI     = syscall.NewCallback(func(this, riid, ppv uintptr) uintptr { *(*uintptr)(unsafe.Pointer(ppv)) = this; return 0 })
	cbAddRef = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
	cbRel    = syscall.NewCallback(func(this uintptr) uintptr { return 1 })
	cbInvoke = syscall.NewCallback(func(this, a, b uintptr) uintptr {
		h := (*comHandler)(unsafe.Pointer(this))
		return h.fn(a, b)
	})
)

func newHandler(fn func(a, b uintptr) uintptr) *comHandler {
	h := &comHandler{vtbl: &[4]uintptr{cbQI, cbAddRef, cbRel, cbInvoke}, fn: fn}
	keep = append(keep, h)
	return h
}

type webview struct {
	env, ctl, wv uintptr
	ready        bool
}

var (
	iidController2 = guid("C979903E-D4CA-4228-92EB-47EE3FA96EAB")
	iidSettings3   = guid("FDB5AB74-AF33-4854-84F0-0A631DEB5EBA")
)

func verLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

func regString(root syscall.Handle, path, name string) string {
	var k syscall.Handle
	if syscall.RegOpenKeyEx(root, u16(path), 0, syscall.KEY_READ|0x0100, &k) != nil {
		return ""
	}
	defer syscall.RegCloseKey(k)
	var typ, n uint32
	if syscall.RegQueryValueEx(k, u16(name), nil, &typ, nil, &n) != nil || n == 0 {
		return ""
	}
	buf := make([]uint16, n/2+1)
	if syscall.RegQueryValueEx(k, u16(name), nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &n) != nil {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func clientDll(dir string) string {
	for _, sub := range []string{`EBWebView\x64\EmbeddedBrowserWebView.dll`, `EBWebView\EmbeddedBrowserWebView.dll`} {
		p := filepath.Join(dir, sub)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// findRuntime locates the installed Evergreen WebView2 runtime's client DLL.
func findRuntime() (string, error) {
	const g = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	type key struct {
		root syscall.Handle
		path string
	}
	keys := []key{
		{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + g},
		{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + g},
		{syscall.HKEY_CURRENT_USER, `Software\Microsoft\EdgeUpdate\Clients\` + g},
	}
	var roots []string
	for _, k := range keys {
		pv := regString(k.root, k.path, "pv")
		loc := regString(k.root, k.path, "location")
		if pv != "" && pv != "0.0.0.0" && loc != "" {
			if d := clientDll(filepath.Join(loc, pv)); d != "" {
				return d, nil
			}
		}
		if loc != "" {
			roots = append(roots, loc)
		}
	}
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if v := os.Getenv(env); v != "" {
			roots = append(roots, filepath.Join(v, `Microsoft\EdgeWebView\Application`))
		}
	}
	for _, r := range roots {
		ents, err := os.ReadDir(r)
		if err != nil {
			continue
		}
		var vers []string
		for _, e := range ents {
			if e.IsDir() && strings.Count(e.Name(), ".") == 3 {
				vers = append(vers, e.Name())
			}
		}
		sort.Slice(vers, func(i, j int) bool { return verLess(vers[j], vers[i]) })
		for _, v := range vers {
			if d := clientDll(filepath.Join(r, v)); d != "" {
				return d, nil
			}
		}
	}
	return "", errors.New("WebView2 runtime not found")
}

// startWebView creates the environment and controller asynchronously; onReady runs on the UI thread.
func startWebView(userData, initJS string, onMsg func(string), onReady func(w *webview)) error {
	os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "FF000000")
	dll, err := findRuntime()
	if err != nil {
		return err
	}
	logf("webview2 client: %s", dll)
	os.MkdirAll(userData, 0755)
	h, _, e := pLoadLibraryExW.Call(up(dll), 0, 0x8)
	if h == 0 {
		return fmt.Errorf("load %s: %v", dll, e)
	}
	proc, err := syscall.GetProcAddress(syscall.Handle(h), "CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		return err
	}
	w := &webview{}
	keep = append(keep, w)
	var ctlDone *comHandler
	ctlDone = newHandler(func(hr, ctl uintptr) uintptr {
		if uint32(hr) != 0 || ctl == 0 {
			fatal(fmt.Sprintf("WebView2 controller failed: 0x%08X", uint32(hr)))
			return 0
		}
		comCall(ctl, 1)
		w.ctl = ctl
		comCall(ctl, 25, uintptr(unsafe.Pointer(&w.wv)))
		if c2 := comQI(ctl, iidController2); c2 != 0 {
			comCall(c2, 27, 0x000000FF)
			comRelease(c2)
		}
		var st uintptr
		comCall(w.wv, 3, uintptr(unsafe.Pointer(&st)))
		if st != 0 {
			dev := uintptr(0)
			if os.Getenv("HEATUP_DEBUG") != "" {
				dev = 1
			}
			comCall(st, 10, 0)   // status bar
			comCall(st, 12, dev) // devtools
			comCall(st, 14, dev) // context menus
			comCall(st, 18, 0)   // zoom control
			if s3 := comQI(st, iidSettings3); s3 != 0 && dev == 0 {
				comCall(s3, 24, 0) // browser accelerator keys
				comRelease(s3)
			}
			comRelease(st)
		}
		msgH := newHandler(func(sender, args uintptr) uintptr {
			var p uintptr
			if comCall(args, 5, uintptr(unsafe.Pointer(&p))) == 0 && p != 0 {
				s := wstr(p)
				pCoTaskMemFree.Call(p)
				onMsg(s)
			}
			return 0
		})
		var tok [8]byte
		comCall(w.wv, 34, uintptr(unsafe.Pointer(msgH)), uintptr(unsafe.Pointer(&tok)))
		js := u16(initJS)
		comCall(w.wv, 27, uintptr(unsafe.Pointer(js)), 0)
		runtime.KeepAlive(js)
		w.ready = true
		w.resize()
		onReady(w)
		return 0
	})
	envDone := newHandler(func(hr, env uintptr) uintptr {
		if uint32(hr) != 0 || env == 0 {
			fatal(fmt.Sprintf("WebView2 environment failed: 0x%08X", uint32(hr)))
			return 0
		}
		comCall(env, 1)
		w.env = env
		if r := comCall(env, 3, hwnd, uintptr(unsafe.Pointer(ctlDone))); uint32(r) != 0 {
			fatal(fmt.Sprintf("CreateCoreWebView2Controller: 0x%08X", uint32(r)))
		}
		return 0
	})
	ud := u16(userData)
	r, _, _ := syscall.SyscallN(proc, 1, 0, uintptr(unsafe.Pointer(ud)), 0, uintptr(unsafe.Pointer(envDone)))
	runtime.KeepAlive(ud)
	if uint32(r) != 0 {
		return fmt.Errorf("CreateWebViewEnvironmentWithOptionsInternal: 0x%08X", uint32(r))
	}
	wvMain = w
	return nil
}

func (w *webview) resize() {
	if w == nil || !w.ready {
		return
	}
	var r rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	comCall(w.ctl, 6, uintptr(unsafe.Pointer(&r)))
}

func (w *webview) visible(on bool) {
	if w == nil || !w.ready {
		return
	}
	v := uintptr(0)
	if on {
		v = 1
	}
	comCall(w.ctl, 4, v)
}

func (w *webview) moved() {
	if w != nil && w.ready {
		comCall(w.ctl, 23)
	}
}

func (w *webview) focus() {
	if w != nil && w.ready {
		comCall(w.ctl, 12, 0)
	}
}

func (w *webview) navigate(url string) {
	p := u16(url)
	comCall(w.wv, 5, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

func (w *webview) navigateString(html string) {
	p := u16(html)
	comCall(w.wv, 6, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

func (w *webview) post(s string) {
	if w == nil || !w.ready {
		return
	}
	p := u16(s)
	comCall(w.wv, 33, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

func (w *webview) close() {
	if w != nil && w.ready {
		w.ready = false
		comCall(w.ctl, 24)
	}
}
