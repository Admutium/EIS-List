package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	tray "github.com/energye/systray"
	wv "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

//go:embed index.html
var page string

//go:embed tray.ico
var icon []byte
var user = windows.NewLazySystemDLL("user32.dll")

//go:uintptrescapes
func call(name string, args ...uintptr) uintptr {
	r, _, _ := user.NewProc(name).Call(args...)
	return r
}
func ptr(s string) uintptr { return uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(s))) }
func fatal(s string)       { call("MessageBoxW", 0, ptr(s), ptr("ЕИС-Лист"), 16); os.Exit(1) }
func main() {
	runtime.LockOSThread()
	exe, _ := os.Executable()
	base := filepath.Dir(exe)
	cache = filepath.Join(os.Getenv("LOCALAPPDATA"), "EIS-List")
	if e := os.MkdirAll(cache, 0700); e != nil {
		fatal(e.Error())
	}
	if len(os.Args) == 2 && os.Args[1] == "--login" {
		startAtLogin()
		return
	}
	login := os.Getenv("EIS_LIST_LOGIN")
	launcher := exe
	restarting := len(os.Args) == 5 && os.Args[4] == "--restart"
	if len(os.Args) >= 3 && os.Args[1] == "--base" {
		base = os.Args[2]
		launcher = filepath.Join(base, "EIS-List.exe")
		if len(os.Args) >= 4 {
			launcher = os.Args[3]
		}
	} else if path := cached(); path != "" {
		if exec.Command(path, "--base", base, launcher).Start() == nil {
			return
		}
	}
	os.Unsetenv("EIS_LIST_LOGIN")
	if login != "" {
		windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS)
	}
	event := claimWindow(restarting, login != "")
	folder = filepath.Join(base, "Data")
	if e := os.MkdirAll(file("Backups"), 0755); e != nil {
		fatal(e.Error())
	}
	if e := os.MkdirAll(file("Sessions"), 0755); e != nil {
		fatal(e.Error())
	}
	w := wv.NewWithOptions(wv.WebViewOptions{DataPath: filepath.Join(cache, "Web"), AutoFocus: true, WindowOptions: wv.WindowOptions{IconId: 1, Title: "ЕИС-Лист " + version, Width: 1280, Height: 800, Center: true}})
	if w == nil {
		fatal("Требуется Microsoft Edge WebView2 Runtime")
	}
	h := uintptr(w.Window())
	w.Bind("loginSettings", loginSettings)
	w.Bind("setLogin", func(s loginConfig) string {
		if e := setLogin(s, launcher); e != nil {
			return e.Error()
		}
		return ""
	})
	mini := false
	saveWindow := func() {
		if !mini {
			rememberWindow(h)
		}
	}
	w.Bind("makeShortcut", func() string { return shortcut(launcher) })
	var hide atomic.Bool
	windowHidden := func() bool { return call("IsWindowVisible", h) == 0 || call("IsIconic", h) != 0 }
	w.Bind("windowHidden", windowHidden)
	w.Bind("windowAction", func(action string) { windowAction(h, action) })
	w.Bind("windowMaximized", func() bool { return call("IsZoomed", h) != 0 })
	var maximized bool
	var prev uintptr
	prev = call("SetWindowLongPtrW", h, ^uintptr(3), syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
		if frameMessage(hwnd, msg, wp, lp, mini) {
			return 0
		}
		if msg == 5 && wp != 1 && maximized != (wp == 2) {
			maximized = wp == 2
			w.Dispatch(func() { w.Eval("if(typeof frameState==='function')frameState(" + strconv.FormatBool(maximized) + ")") })
		}
		// WM_SHOWWINDOW and WM_SIZE also cover hiding to the tray and minimizing.
		if msg == 24 || msg == 5 && (wp == 1 || wp == 0 || wp == 2) {
			w.Dispatch(func() {
				w.Eval("if(typeof trayVisibility==='function')trayVisibility(" + strconv.FormatBool(windowHidden()) + ")")
			})
		}
		if msg == 16 || msg == 17 {
			saveWindow()
		}
		if msg == 16 && hide.Load() {
			call("ShowWindow", hwnd, 0)
			return 0
		}
		return call("CallWindowProcW", prev, hwnd, msg, wp, lp)
	}))
	call("SetWindowPos", h, 0, 0, 0, 0, 0, 0x37) // SWP_FRAMECHANGED, keep size, position, focus and Z order
	restoreWindow(h)
	if login == "tray" {
		call("ShowWindow", h, 0)
	}
	show := func() {
		w.Dispatch(func() {
			if call("IsIconic", h) != 0 {
				call("ShowWindow", h, 9)
			} else {
				call("ShowWindow", h, 5)
			}
			call("SetForegroundWindow", h)
		})
	}
	go func() {
		for {
			if _, err := windows.WaitForSingleObject(event, windows.INFINITE); err != nil {
				return
			}
			show()
		}
	}()
	popup := newPopup(func(ticket int, open bool) {
		if open {
			show()
		}
		w.Dispatch(func() { w.Eval("acknowledge(" + strconv.Itoa(ticket) + "," + strconv.FormatBool(open) + ")") })
	})
	w.Bind("showNotice", func(n notice) { w.Dispatch(func() { popup.update(n) }) })
	host, _ := os.Hostname()
	session := file("Sessions/" + host + "-" + strconv.Itoa(os.Getpid()) + ".json")
	defer os.Remove(session)
	var status atomic.Value
	var checking atomic.Bool
	status.Store(UpdateInfo{Status: "Проверка GitHub…"})
	check := func() {
		if !checking.CompareAndSwap(false, true) {
			return
		}
		defer checking.Store(false)
		status.Store(UpdateInfo{Status: "Проверка GitHub…"})
		var info UpdateInfo
		info.Status = update(&info)
		if info.Tag == "" {
			if p := cached(); p != "" {
				info.Tag = filepath.Base(p[:len(p)-4])
			}
		}
		status.Store(info)
	}
	w.Bind("updateInfo", func() UpdateInfo { return status.Load().(UpdateInfo) })
	w.Bind("restartUpdate", func(tag string) string {
		path := cached()
		if path == "" || filepath.Base(path) != tag+".exe" {
			return "Проверка обновления не пройдена. Повторите проверку GitHub."
		}
		if err := exec.Command(path, "--base", base, launcher, "--restart").Start(); err != nil {
			return err.Error()
		}
		w.Terminate()
		return ""
	})
	var profileID atomic.Int64
	w.Bind("chooseFolder", func() string {
		if profileID.Load() != 1 {
			return ""
		}
		return browseFolder(h)
	})
	w.Bind("docRequest", func(id int, op string, s DocSettings, r DocRow, b Bundle) {
		go func() {
			result := map[string]any{}
			var err error
			if profileID.Load() != 1 {
				result["error"] = "Только для администратора"
			} else {
				switch op {
				case "plan":
					result["bundle"], err = planDocuments(s, r)
				case "check":
					err = checkRoot(s.Root)
				case "missing":
					result["missing"], err = missingDocuments(b)
				case "create":
					result["count"], err = createDocuments(b)
				case "open":
					err = explorer(b.Path)
				default:
					result["error"] = "Неизвестная команда"
				}
				if err != nil {
					result["error"] = err.Error()
				}
			}
			payload, _ := json.Marshal(result)
			w.Dispatch(func() { w.Eval("receive(" + strconv.Itoa(id) + "," + string(payload) + ")") })
		}()
	})
	go func() {
		for {
			check()
			time.Sleep(6 * time.Hour)
		}
	}()
	w.Bind("native", func(action string, value string) {
		switch action {
		case "profile":
			n, _ := strconv.ParseInt(value, 10, 64)
			profileID.Store(n)
		case "remember":
			replace(filepath.Join(cache, "profile"), []byte(value))
		case "copy":
			clipboard(h, value)
		case "update":

			go check()
		case "quit":
			w.Terminate()
		case "hide":
			hide.Store(value == "true")
		case "mini":
			if value == "true" {
				saveWindow()
				mini = true
				enterMini(h)
			} else {
				call("ShowWindow", h, 9)
				call("SetWindowPos", h, ^uintptr(1), 0, 0, 0, 0, 3)
				mini = false
				restoreWindow(h)
			}
		case "tip":
			tray.SetTooltip(value)

		}
	})
	w.Bind("syncDB", func(id, rev int, change, profile string, editing int) {
		go func() {
			var d Database
			var e error
			if (strings.HasPrefix(change, "purge:") || strings.HasPrefix(change, "merge:") || strings.HasPrefix(change, "users:")) && profileID.Load() != 1 {
				e = errors.New("Только для администратора")
			} else {
				d, e = transact(rev, change)
			}
			result := map[string]any{"cleanupFailed": cleanupFailed.Load(), "windows": systemInfo(), "db": d, "version": version, "update": status.Load().(UpdateInfo).Status, "host": host, "folder": folder}
			saved, _ := os.ReadFile(filepath.Join(cache, "profile"))
			result["remember"], _ = strconv.Atoi(string(saved))
			if e != nil {
				result["error"] = e.Error()
			} else {
				if profile != "" {
					p, _ := json.Marshal([]string{host, profile, version, strconv.Itoa(editing)})
					replace(session, p)
				} else {
					os.Remove(session)
				}
				var online [][]string
				entries, _ := os.ReadDir(file("Sessions"))
				for _, entry := range entries {
					if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) < 30*time.Second {
						b, _ := os.ReadFile(file("Sessions/" + entry.Name()))
						var pair []string
						if json.Unmarshal(b, &pair) == nil && len(pair) >= 2 {
							if len(pair) < 4 {
								pair = append(pair[:2], "версия неизвестна", "0")
							}
							if entry.Name() == filepath.Base(session) {
								pair[3] = "0"
							}
							online = append(online, pair)
						}
					}
				}
				result["online"] = online
				if st, err := os.Stat(file("journal.json")); err == nil {
					result["size"] = st.Size()
				}
			}
			b, _ := json.Marshal(result)
			w.Dispatch(func() { w.Eval("receive(" + strconv.Itoa(id) + "," + string(b) + ")") })
		}()
	})
	go func() {
		runtime.LockOSThread()
		tray.Run(func() {
			tray.SetIcon(icon)
			tray.SetTooltip("ЕИС-Лист")
			openFromTray := func() {
				show()
				w.Dispatch(func() {
					if popup.Ticket != 0 && !popup.Popup {
						popup.finish(true)
					}
				})
			}
			tray.SetOnDClick(func(tray.IMenu) { openFromTray() })
			tray.SetOnRClick(func(m tray.IMenu) { m.ShowMenu() })
			tray.AddMenuItem("Открыть", "").Click(openFromTray)
			tray.AddMenuItem("Добавить УПД", "").Click(func() { show(); w.Dispatch(func() { w.Eval("openNew()") }) })
			tray.AddMenuItem("Завершить программу", "").Click(func() { w.Dispatch(w.Terminate) })
		}, nil)
	}()
	w.SetHtml(page)
	w.Run()
	saveWindow()
	tray.Quit()
}

func clipboard(h uintptr, s string) {
	data, e := windows.UTF16FromString(s)
	if e != nil || call("OpenClipboard", h) == 0 {
		return
	}
	defer call("CloseClipboard")
	k := windows.NewLazySystemDLL("kernel32.dll")
	mem, _, _ := k.NewProc("GlobalAlloc").Call(2, uintptr(len(data)*2))
	if mem == 0 {
		return
	}
	p, _, _ := k.NewProc("GlobalLock").Call(mem)
	if p != 0 {
		copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(data)), data)
		k.NewProc("GlobalUnlock").Call(mem)
		call("EmptyClipboard")
		if call("SetClipboardData", 13, mem) != 0 {
			return
		}
	}
	k.NewProc("GlobalFree").Call(mem)
}
