//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const uninstKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\HeatUp`

func installedDir() string {
	d := regString(syscall.HKEY_CURRENT_USER, uninstKey, "InstallLocation")
	if d != "" {
		if _, err := os.Stat(filepath.Join(d, appName+".exe")); err == nil {
			return d
		}
	}
	return ""
}

func defaultDir() string {
	if d := installedDir(); d != "" {
		return d
	}
	base := knownFolder(fidUserProgramFiles)
	if base == "" {
		base = filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs")
	}
	return filepath.Join(base, appName)
}

func runSetup() {
	size := int64(0)
	if st, err := os.Stat(exePath); err == nil {
		size = st.Size()
	}
	init, _ := json.Marshal(map[string]any{
		"mode": "setup", "lang": uiLang, "version": version, "path": defaultDir(),
		"update": installedDir() != "" && !demo, "mb": float64(size*10/(1<<20)) / 10, "demo": demo,
	})
	minW, minH = 420, 320
	createWindow(setupClass, 620, 470)
	err := startWebView(filepath.Join(localDir, "SetupWebView2"), "window.HU_HOST="+string(init)+";", onMessage, func(w *webview) {
		w.navigateString(setupHTML)
	})
	if err != nil {
		noRuntime(err)
		return
	}
	loop()
}

func closeRunningApp() {
	h, _, _ := pFindWindowW.Call(up(appClass), 0)
	if h == 0 {
		return
	}
	pPostMessageW.Call(h, wmClose, 0, 0)
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if ok, _, _ := pIsWindow.Call(h); ok == 0 {
			break
		}
	}
	time.Sleep(600 * time.Millisecond)
}

func doInstall(dir string, desktop bool) {
	runtime.LockOSThread()
	pCoInitializeEx.Call(0, 2)
	defer pCoUninitialize.Call()
	prog := func(p float64, step string) { send(map[string]any{"t": "prog", "p": p, "step": step}) }
	fail := func(code string, err error) {
		logf("install failed (%s): %v", code, err)
		send(map[string]any{"t": "error", "code": code, "msg": err.Error()})
	}
	dir = filepath.Clean(strings.TrimSpace(dir))
	if dir == "" || !filepath.IsAbs(dir) {
		fail("other", errors.New("bad path"))
		return
	}
	prog(0.04, "prep")
	closeRunningApp()
	if err := os.MkdirAll(dir, 0755); err != nil {
		fail("access", err)
		return
	}
	if f, err := os.CreateTemp(dir, ".heatup-*"); err != nil {
		fail("access", err)
		return
	} else {
		f.Close()
		os.Remove(f.Name())
	}
	time.Sleep(180 * time.Millisecond)

	dst := filepath.Join(dir, appName+".exe")
	src, err := os.Open(exePath)
	if err != nil {
		fail("other", err)
		return
	}
	st, _ := src.Stat()
	tmp := dst + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		src.Close()
		fail("access", err)
		return
	}
	buf := make([]byte, 128<<10)
	var done int64
	total := st.Size()
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				out.Close()
				src.Close()
				os.Remove(tmp)
				fail("other", werr)
				return
			}
			done += int64(n)
			prog(0.08+0.6*float64(done)/float64(total), "copy")
			time.Sleep(14 * time.Millisecond)
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			src.Close()
			os.Remove(tmp)
			fail("other", rerr)
			return
		}
	}
	out.Close()
	src.Close()
	var rerr error
	for i := 0; i < 15; i++ {
		if rerr = os.Rename(tmp, dst); rerr == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if rerr != nil {
		os.Remove(tmp)
		fail("busy", rerr)
		return
	}

	prog(0.74, "icon")
	ico := filepath.Join(dir, appName+".ico")
	os.WriteFile(ico, iconICO, 0644)
	time.Sleep(160 * time.Millisecond)

	prog(0.84, "shortcuts")
	if p := knownFolder(fidPrograms); p != "" {
		if err := makeShortcut(filepath.Join(p, appName+".lnk"), dst, dir, ico); err != nil {
			logf("start menu shortcut: %v", err)
		}
	}
	if d := knownFolder(fidDesktop); d != "" {
		lnk := filepath.Join(d, appName+".lnk")
		if desktop {
			if err := makeShortcut(lnk, dst, dir, ico); err != nil {
				logf("desktop shortcut: %v", err)
			}
		}
	}
	time.Sleep(160 * time.Millisecond)

	prog(0.93, "register")
	if err := register(dir, dst, ico, total); err != nil {
		logf("register: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	logf("installed to %s", dir)
	send(map[string]any{"t": "done", "path": dir})
}

func makeShortcut(lnk, target, workDir, icon string) error {
	psl := coCreate("00021401-0000-0000-C000-000000000046", "000214F9-0000-0000-C000-000000000046")
	if psl == 0 {
		return errors.New("IShellLink unavailable")
	}
	defer comRelease(psl)
	comCall(psl, 20, up(target))
	comCall(psl, 9, up(workDir))
	comCall(psl, 17, up(icon), 0)
	comCall(psl, 7, up(appName))
	pf := comQI(psl, guid("0000010b-0000-0000-C000-000000000046"))
	if pf == 0 {
		return errors.New("IPersistFile unavailable")
	}
	defer comRelease(pf)
	if r := comCall(pf, 6, up(lnk), 1); uint32(r) != 0 {
		return errors.New("IPersistFile.Save failed")
	}
	return nil
}

func regSet(k uintptr, name string, v any) {
	switch t := v.(type) {
	case string:
		s, _ := syscall.UTF16FromString(t)
		pRegSetValueExW.Call(k, up(name), 0, regSZ, uintptr(unsafe.Pointer(&s[0])), uintptr(len(s)*2))
	case uint32:
		pRegSetValueExW.Call(k, up(name), 0, regDWORD, uintptr(unsafe.Pointer(&t)), 4)
	}
}

func register(dir, exe, ico string, size int64) error {
	var k uintptr
	r, _, _ := pRegCreateKeyExW.Call(hkcu, up(uninstKey), 0, 0, 0, keyWrite, 0, uintptr(unsafe.Pointer(&k)), 0)
	if r != 0 {
		return syscall.Errno(r)
	}
	defer pRegCloseKey.Call(k)
	regSet(k, "DisplayName", appName)
	regSet(k, "DisplayVersion", version)
	regSet(k, "Publisher", appName)
	regSet(k, "DisplayIcon", ico)
	regSet(k, "InstallLocation", dir)
	regSet(k, "InstallDate", time.Now().Format("20060102"))
	regSet(k, "UninstallString", `"`+exe+`" --uninstall`)
	regSet(k, "QuietUninstallString", `"`+exe+`" --uninstall`)
	regSet(k, "NoModify", uint32(1))
	regSet(k, "NoRepair", uint32(1))
	regSet(k, "EstimatedSize", uint32(size/1024+64))
	return nil
}

func launchInstalled(dir string) {
	if dir == "" {
		dir = installedDir()
	}
	exe := filepath.Join(dir, appName+".exe")
	pAllowSetForegroundWindow.Call(^uintptr(0))
	cmd := exec.Command(exe)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		logf("launch: %v", err)
	}
	pPostMessageW.Call(hwnd, wmClose, 0, 0)
}

func runUninstall() {
	ask := tr("Удалить Heat Up с этого компьютера?\n\nТвои привычки и отметки останутся в папке %APPDATA%\\Heat Up — если поставишь Heat Up снова, они вернутся.",
		"Remove Heat Up from this PC?\n\nYour habits and check-ins stay in %APPDATA%\\Heat Up, so they come back if you reinstall.")
	if msgBox(ask, tr("Удаление Heat Up", "Uninstall Heat Up"), mbYesNo|mbIconQuestion) != idYes {
		return
	}
	closeRunningApp()
	dir := filepath.Dir(exePath)
	for _, f := range []string{knownFolder(fidPrograms), knownFolder(fidDesktop)} {
		if f != "" {
			os.Remove(filepath.Join(f, appName+".lnk"))
		}
	}
	pRegDeleteTreeW.Call(hkcu, up(uninstKey))
	pRegDeleteKeyW.Call(hkcu, up(uninstKey))
	os.Remove(filepath.Join(dir, appName+".ico"))
	os.RemoveAll(filepath.Join(localDir, "app"))
	os.RemoveAll(filepath.Join(localDir, "SetupWebView2"))
	logf("uninstalled from %s", dir)
	msgBox(tr("Heat Up удалён.", "Heat Up has been removed."), appName, mbOK|mbIconInfo)
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
		CmdLine:       `cmd.exe /D /C ping 127.0.0.1 -n 3 >nul & del /f /q "` + exePath + `" & rmdir /q "` + dir + `"`,
	}
	cmd.Start()
}

/* ---------------- shell dialogs ---------------- */

func shellItem(path string) uintptr {
	var it uintptr
	r, _, _ := pSHCreateItemFromParsingName.Call(up(path), 0, uintptr(unsafe.Pointer(guid("43826d1e-e718-42ee-bc55-a1e261c37bfe"))), uintptr(unsafe.Pointer(&it)))
	if r != 0 {
		return 0
	}
	return it
}

func resultPath(dlg uintptr) (string, bool) {
	var it uintptr
	if comCall(dlg, 20, uintptr(unsafe.Pointer(&it))) != 0 || it == 0 {
		return "", false
	}
	defer comRelease(it)
	var p uintptr
	if comCall(it, 5, 0x80058000, uintptr(unsafe.Pointer(&p))) != 0 || p == 0 {
		return "", false
	}
	s := wstr(p)
	pCoTaskMemFree.Call(p)
	return s, s != ""
}

func folderDialog(start string) (string, bool) {
	dlg := coCreate("DC1C5A9C-E88A-4dde-A5A1-60F82A20AEF7", "d57c7288-d4ad-4768-be02-9d969532d960")
	if dlg == 0 {
		return "", false
	}
	defer comRelease(dlg)
	var opts uint32
	comCall(dlg, 10, uintptr(unsafe.Pointer(&opts)))
	comCall(dlg, 9, uintptr(opts|0x20|0x40|0x800))
	comCall(dlg, 17, up(tr("Куда установить Heat Up", "Where to install Heat Up")))
	for d := start; d != "" && d != filepath.Dir(d); d = filepath.Dir(d) {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			if it := shellItem(d); it != 0 {
				comCall(dlg, 12, it)
				comRelease(it)
			}
			break
		}
	}
	if comCall(dlg, 3, hwnd) != 0 {
		return "", false
	}
	p, ok := resultPath(dlg)
	if !ok {
		return "", false
	}
	if !strings.EqualFold(filepath.Base(p), appName) {
		p = filepath.Join(p, appName)
	}
	return p, true
}

type filterSpec struct{ name, spec *uint16 }

func saveDialog(name string) (string, bool) {
	dlg := coCreate("C0B4E2F3-BA21-4773-8DBA-335EC946EB8B", "84bccd23-5fde-4cdb-aea4-af64b83d78ab")
	if dlg == 0 {
		return "", false
	}
	defer comRelease(dlg)
	f := []filterSpec{{u16(tr("Резервная копия Heat Up", "Heat Up backup")), u16("*.json")}}
	comCall(dlg, 4, 1, uintptr(unsafe.Pointer(&f[0])))
	comCall(dlg, 15, up(name))
	comCall(dlg, 22, up("json"))
	comCall(dlg, 17, up(tr("Сохранить резервную копию", "Save backup")))
	if comCall(dlg, 3, hwnd) != 0 {
		return "", false
	}
	runtime.KeepAlive(f)
	return resultPath(dlg)
}
