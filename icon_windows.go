//go:build windows

package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"unsafe"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/sys/windows"
)

// The console window gets the BlankCloud icon while the player runs, so it is easy
// to tell apart from other terminals in Alt+Tab and on the taskbar. The previous
// icon is restored on exit. (Windows Terminal draws its own icon; this affects the
// classic console window — cmd.exe, PowerShell, Win+R.)

//go:embed assets/icon.png
var iconPNG []byte

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	procSendMessage       = user32.NewProc("SendMessageW")
	procCreateIconFromRes = user32.NewProc("CreateIconFromResourceEx")
	procGetConsoleWindow  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")
)

const (
	wmSetIcon = 0x0080
	wmGetIcon = 0x007F
	iconSmall = 0
	iconBig   = 1
)

// hicon builds a Windows icon of the given size from the embedded PNG
// (CreateIconFromResourceEx accepts PNG data directly since Windows Vista)
func hicon(src image.Image, size int) uintptr {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	var buf bytes.Buffer
	if png.Encode(&buf, dst) != nil {
		return 0
	}
	b := buf.Bytes()
	h, _, _ := procCreateIconFromRes.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 1, 0x00030000, uintptr(size), uintptr(size), 0)
	return h
}

// setWindowIcon sets the icon and returns a function that puts the old one back
func setWindowIcon() func() {
	hwnd, _, _ := procGetConsoleWindow.Call()
	if hwnd == 0 {
		return func() {}
	}
	src, err := png.Decode(bytes.NewReader(iconPNG))
	if err != nil {
		return func() {}
	}
	small, big := hicon(src, 16), hicon(src, 48)
	if small == 0 || big == 0 {
		return func() {}
	}
	oldSmall, _, _ := procSendMessage.Call(hwnd, wmGetIcon, iconSmall, 0)
	oldBig, _, _ := procSendMessage.Call(hwnd, wmGetIcon, iconBig, 0)
	procSendMessage.Call(hwnd, wmSetIcon, iconSmall, small)
	procSendMessage.Call(hwnd, wmSetIcon, iconBig, big)
	return func() {
		procSendMessage.Call(hwnd, wmSetIcon, iconSmall, oldSmall)
		procSendMessage.Call(hwnd, wmSetIcon, iconBig, oldBig)
	}
}
