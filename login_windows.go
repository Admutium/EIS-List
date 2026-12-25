package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const runName = "EIS-List"

type loginConfig struct {
	Enabled, Tray bool
	Delay         int
	Launcher      string
}

func loginCommand() string { return `"` + filepath.Join(cache, "Login.exe") + `" --login` }
func loginSettings() loginConfig {
	s := loginConfig{Tray: true, Delay: 30}
	b, _ := os.ReadFile(filepath.Join(cache, "login.json"))
	json.Unmarshal(b, &s)
	s.Enabled = false
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err == nil {
		defer key.Close()
		value, _, e := key.GetStringValue(runName)
		s.Enabled = e == nil && value == loginCommand()
	}
	return s
}

func setLogin(s loginConfig, launcher string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if old, _, e := key.GetStringValue(runName); e == nil && old != loginCommand() {
		return windows.ERROR_ALREADY_EXISTS
	}
	if !s.Enabled {
		err = key.DeleteValue(runName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	if s.Delay < 0 || s.Delay > 300 {
		return windows.ERROR_INVALID_PARAMETER
	}
	// A local launcher can wait for the office share even before it is mapped.
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	if err = replace(filepath.Join(cache, "Login.exe"), b); err != nil {
		return err
	}
	s.Launcher = launcher
	data, _ := json.Marshal(s)
	if err = replace(filepath.Join(cache, "login.json"), data); err != nil {
		return err
	}
	return key.SetStringValue(runName, loginCommand())
}

func startAtLogin() {
	windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS)
	s := loginSettings()
	if !s.Enabled || s.Delay < 0 || s.Delay > 300 || !filepath.IsAbs(s.Launcher) {
		return
	}
	time.Sleep(time.Duration(s.Delay) * time.Second)
	mode := "window"
	if s.Tray {
		mode = "tray"
	}
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		if loginSettings() != s {
			return
		}
		if _, err := os.Stat(s.Launcher); err == nil {
			cmd := exec.Command(s.Launcher)
			cmd.Env = append(os.Environ(), "EIS_LIST_LOGIN="+mode)
			if cmd.Start() == nil {
				return
			}
		}
		time.Sleep(15 * time.Second)
	}
}
