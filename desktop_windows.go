package main

import (
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

// One owner per interactive Windows session. A second launch signals the owner.
func claimWindow(restarting, login bool) windows.Handle {
	event, e := windows.CreateEvent(nil, 0, 0, windows.StringToUTF16Ptr(`Local\EIS-List-show`))
	if e != nil && e != windows.ERROR_ALREADY_EXISTS {
		fatal(e.Error())
	}
	lock, e := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(`Local\EIS-List-main`))
	if e != nil && e != windows.ERROR_ALREADY_EXISTS {
		fatal(e.Error())
	}
	var wait uint32
	if restarting {
		wait = 15000
	}
	status, e := windows.WaitForSingleObject(lock, wait)
	if e != nil {
		fatal(e.Error())
	}
	if status == uint32(windows.WAIT_TIMEOUT) {
		if login {
			os.Exit(0)
		}
		call("AllowSetForegroundWindow", 0xffffffff)
		windows.SetEvent(event)
		os.Exit(0)
	}
	// The locked main thread owns the mutex until process termination.
	return event
}

type placement struct {
	Length, Flags, Show uint32
	Min, Max            [2]int32
	Normal              [4]int32
}

func rememberWindow(h uintptr) {
	var p placement
	p.Length = uint32(unsafe.Sizeof(p))
	if call("GetWindowPlacement", h, uintptr(unsafe.Pointer(&p))) == 0 || p.Show == 0 {
		return
	}
	if p.Show == 3 || p.Flags&2 != 0 {
		p.Show = 3
	} else {
		p.Show = 1
	}
	p.Flags = 0
	b, _ := json.Marshal(p)
	replace(filepath.Join(cache, "window.json"), b)
}
func restoreWindow(h uintptr) {
	var p placement
	b, _ := os.ReadFile(filepath.Join(cache, "window.json"))
	if json.Unmarshal(b, &p) != nil || p.Length != uint32(unsafe.Sizeof(p)) || (p.Show != 1 && p.Show != 3) {
		return
	}
	if call("MonitorFromRect", uintptr(unsafe.Pointer(&p.Normal)), 0) == 0 {
		return
	}
	call("SetWindowPlacement", h, uintptr(unsafe.Pointer(&p)))
}
func shortcut(launcher string) string {
	if _, e := os.Stat(launcher); e != nil {
		return "Не найден основной EXE"
	}
	system, e := windows.GetSystemDirectory()
	if e != nil {
		return e.Error()
	}
	// Pass the path as data, never interpolate a network path into PowerShell.
	cmd := exec.Command(filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", `
 $ErrorActionPreference='Stop'
 $path=Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'ЕИС-Лист.lnk'
 $shell=New-Object -ComObject WScript.Shell
 $link=$shell.CreateShortcut($path)
 if((Test-Path -LiteralPath $path) -and $link.TargetPath -ne $env:EIS_LAUNCHER){exit 2}
 $link.TargetPath=$env:EIS_LAUNCHER
 $link.WorkingDirectory=[IO.Path]::GetDirectoryName($env:EIS_LAUNCHER)
 $link.IconLocation=$env:EIS_LAUNCHER+',0'
 $link.Arguments=''
 $link.Save()`)
	cmd.Env = append(os.Environ(), "EIS_LAUNCHER="+launcher)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if e = cmd.Run(); e != nil {
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 2 {
			return "Ярлык с таким именем уже ведёт к другому файлу"
		}
		return "Не удалось создать ярлык. Проверьте доступ к рабочему столу и PowerShell."
	}
	return "Ярлык ЕИС-Лист на рабочем столе готов"
}
func systemInfo() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("Windows %d.%d, сборка %d, x64", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}
