package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"unsafe"
)

func browseFolder(owner uintptr) string {
	var info struct {
		owner, root     uintptr
		display, title  *uint16
		flags           uint32
		callback, param uintptr
		image           int32
	}
	var display, path [260]uint16
	info.owner = owner
	info.display = &display[0]
	info.title = windows.StringToUTF16Ptr("Выберите папку для документов")
	info.flags = 0x51
	shell := windows.NewLazySystemDLL("shell32.dll")
	id, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	if id == 0 {
		return ""
	}
	defer windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree").Call(id)
	ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(id, uintptr(unsafe.Pointer(&path[0])))
	if ok == 0 {
		return ""
	}
	return windows.UTF16ToString(path[:])
}
func explorer(path string) error {
	if err := absolute(path); err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("Это не папка")
	}
	win, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	return exec.Command(filepath.Join(win, "explorer.exe"), filepath.Clean(path)).Start()
}
