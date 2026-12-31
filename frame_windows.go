package main

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

type monitorArea struct {
	Size         uint32
	Bounds, Work windows.Rect
	Flags        uint32
}

func workArea(h uintptr) (windows.Rect, bool) {
	var m monitorArea
	m.Size = uint32(unsafe.Sizeof(m))
	monitor := call("MonitorFromWindow", h, 2)
	ok := call("GetMonitorInfoW", monitor, uintptr(unsafe.Pointer(&m)))
	return m.Work, ok != 0
}

// Keep WS_OVERLAPPEDWINDOW for Windows' native move, sizing and snap loops.
// Remove only the space reserved for the system caption and sizing frame.
func frameMessage(h, msg, wp, lp uintptr, mini bool) bool {
	switch msg {
	case 0x83: // WM_NCCALCSIZE. Both forms begin with the proposed window RECT.
		if lp != 0 && call("IsZoomed", h) != 0 {
			if area, ok := workArea(h); ok {
				r := (*windows.Rect)(unsafe.Pointer(lp))
				r.Left = max(r.Left, area.Left)
				r.Top = max(r.Top, area.Top)
				r.Right = min(r.Right, area.Right)
				r.Bottom = min(r.Bottom, area.Bottom)
			}
		}
		return true
	case 0x24: // WM_GETMINMAXINFO
		if lp != 0 {
			info := (*[5][2]int32)(unsafe.Pointer(lp))
			info[3] = [2]int32{620, 460}
			if mini {
				info[3] = [2]int32{350, 320}
			}
		}
		return true
	}
	return false
}

func windowAction(h uintptr, action string) {
	switch action {
	case "close":
		call("PostMessageW", h, 16, 0, 0) // use normal WM_CLOSE including the tray preference
	case "minimize":
		call("PostMessageW", h, 0x112, 0xf020, 0)
	case "maximize":
		cmd := uintptr(0xf030)
		if call("IsZoomed", h) != 0 {
			cmd = 0xf120
		}
		call("PostMessageW", h, 0x112, cmd, 0)
	default:
		hit := map[string]uintptr{"move": 2, "w": 10, "e": 11, "n": 12, "nw": 13, "ne": 14, "s": 15, "sw": 16, "se": 17}[action]
		if hit == 0 || (hit != 2 && call("IsZoomed", h) != 0) || call("GetAsyncKeyState", 1)&0x8000 == 0 {
			return
		}
		var pt [2]int32
		if call("GetCursorPos", uintptr(unsafe.Pointer(&pt))) == 0 {
			return
		}
		pos := uintptr(uint16(pt[0])) | uintptr(uint16(pt[1]))<<16
		call("ReleaseCapture")
		// Post rather than starting a nested Windows move loop in a WebView callback.
		call("PostMessageW", h, 0xa1, hit, pos)
	}
}

func enterMini(h uintptr) {
	area, ok := workArea(h)
	if !ok {
		area = windows.Rect{Right: 1280, Bottom: 800}
	}
	call("ShowWindow", h, 9)
	call("SetWindowPos", h, ^uintptr(0), uintptr(area.Left+12), uintptr(area.Top+12),
		uintptr(min(390, max(350, area.Right-area.Left-24))), uintptr(min(780, max(320, area.Bottom-area.Top-24))), 0)
}
