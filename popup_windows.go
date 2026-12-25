package main

import (
	_ "embed"
	"strings"
	"syscall"
	"unsafe"

	tray "github.com/energye/systray"
	"golang.org/x/sys/windows"
)

//go:embed pulse.ico
var pulse []byte

type notice struct {
	Ticket, Seconds                    int
	Lines                              []string
	Popup, Blink, Sound, Urgent, Light bool
}

// All state and drawing lives on the main Windows message loop.
type popupWindow struct {
	notice
	hwnd, prev     uintptr
	area           [4]int32
	ticks, elapsed int
	lit            bool
	done           func(int, bool)
}

func newPopup(done func(int, bool)) *popupWindow {
	p := &popupWindow{done: done}
	// STATIC, WS_POPUP, WS_EX_NOACTIVATE | TOOLWINDOW | TOPMOST.
	p.hwnd = call("CreateWindowExW", 0x08000088, ptr("STATIC"), 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if p.hwnd != 0 {
		p.prev = call("SetWindowLongPtrW", p.hwnd, ^uintptr(3), syscall.NewCallback(p.proc))
	}
	return p
}
func (p *popupWindow) proc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x21:
		return 3 // MA_NOACTIVATE
	case 0x84:
		return 1 // HTCLIENT
	case 0x202:
		p.finish(!(int32(int16(lp)) >= p.area[2]-p.area[0]-46 && int16(lp>>16) < 44))
		return 0
	case 0x113:
		if p.Ticket != 0 {
			p.tick()
		}
		return 0
	case 15:
		var ps struct {
			DC              uintptr
			Erase           int32
			Rect            [4]int32
			Restore, Update int32
			Reserved        [32]byte
		}
		dc := call("BeginPaint", h, uintptr(unsafe.Pointer(&ps)))
		if dc != 0 {
			p.paint(dc)
		}
		call("EndPaint", h, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 20:
		return 1
	}
	return call("CallWindowProcW", p.prev, h, msg, wp, lp)
}
func (p *popupWindow) light(on bool) {
	if p.lit == on {
		return
	}
	p.lit = on
	if on {
		tray.SetIcon(pulse)
	} else {
		tray.SetIcon(icon)
	}
}
func (p *popupWindow) finish(open bool) {
	t := p.Ticket
	p.update(notice{})
	if t != 0 {
		p.done(t, open)
	}
}
func (p *popupWindow) tick() {
	p.ticks++
	if p.Blink && p.ticks%4 == 0 {
		p.light((p.Urgent || p.ticks < 40) && !p.lit)
	}
	if p.Urgent && (p.Popup || p.Blink) {
		return
	}
	var point [2]int32
	a := p.area
	if p.Popup && call("GetCursorPos", uintptr(unsafe.Pointer(&point))) != 0 && point[0] >= a[0] && point[0] < a[2] && point[1] >= a[1] && point[1] < a[3] {
		return
	}
	p.elapsed++
	if p.elapsed >= max(p.Seconds*4, 4) && (!p.Blink || p.ticks >= 40) {
		p.finish(false)
	} else if p.Popup && p.elapsed >= p.Seconds*4 {
		call("ShowWindow", p.hwnd, 0)
		p.Popup = false
	}
}
func (p *popupWindow) update(n notice) {
	if p.hwnd == 0 {
		if n.Ticket != 0 {
			p.done(n.Ticket, false)
		}
		return
	}
	call("KillTimer", p.hwnd, 1)
	p.notice = n
	p.ticks, p.elapsed = 0, 0
	p.light(n.Blink)
	if !n.Popup {
		call("ShowWindow", p.hwnd, 0)
	}
	if n.Ticket == 0 {
		return
	}
	if n.Sound {
		call("MessageBeep", 0x40)
	}
	if n.Popup {
		var a [4]int32
		call("SystemParametersInfoW", 48, 0, uintptr(unsafe.Pointer(&a)), 0)
		width, height := int32(396), int32(24+len(n.Lines)*27)
		x, y := a[2]-width-16, a[3]-height-16
		p.area = [4]int32{x, y, x + width, y + height}
		call("SetWindowPos", p.hwnd, ^uintptr(0), uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0x50)
		call("InvalidateRect", p.hwnd, 0, 1)
	}
	call("SetTimer", p.hwnd, 1, 250, 0)
}

var gdiDLL = windows.NewLazySystemDLL("gdi32.dll")

func gdi(name string, args ...uintptr) uintptr {
	r, _, _ := gdiDLL.NewProc(name).Call(args...)
	return r
}
func (p *popupWindow) paint(dc uintptr) {
	// Windows COLORREF uses BGR order.
	bg, fg, accent := uintptr(0x664b3c), uintptr(0xfff7f0), uintptr(0xc8ed70)
	if p.Light {
		bg, fg, accent = 0xfffaf6, 0x553824, 0x596800
	}
	if p.Urgent {
		accent = 0x94a4ff
		if p.Light {
			accent = 0x3132ad
		}
	}
	width, height := p.area[2]-p.area[0], p.area[3]-p.area[1]
	fill := func(w int32, c uintptr) {
		brush := gdi("CreateSolidBrush", c)
		rect := [4]int32{0, 0, w, height}
		call("FillRect", dc, uintptr(unsafe.Pointer(&rect)), brush)
		gdi("DeleteObject", brush)
	}
	fill(width, bg)
	fill(5, accent)
	gdi("SetBkMode", dc, 1)
	draw := func(s string, x, y, right int32, color, weight uintptr) {
		font := gdi("CreateFontW", ^uintptr(15), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, ptr("Segoe UI"))
		old := gdi("SelectObject", dc, font)
		gdi("SetTextColor", dc, color)
		rect := [4]int32{x, y, right, y + 27}
		call("DrawTextW", dc, ptr(strings.ReplaceAll(s, "\x00", " ")), ^uintptr(0), uintptr(unsafe.Pointer(&rect)), 0x8824)
		gdi("SelectObject", dc, old)
		gdi("DeleteObject", font)
	}
	for i, s := range p.Lines {
		color, weight, right := fg, uintptr(400), width-18
		if i == 0 || i == len(p.Lines)-1 {
			color, weight = accent, 650
		}
		if i == 0 {
			right -= 32
		}
		if i == 1 {
			weight = 700
		}
		draw(s, 20, int32(12+i*27), right, color, weight)
	}
	draw("×", width-30, 10, width, fg, 700)
}
