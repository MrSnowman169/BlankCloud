package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"
	qrcode "github.com/skip2/go-qrcode"
)

// viewLink: the pairing screen — the QR code as large as the window allows (every
// module is a whole number of cells, or scanners fail), drawn dark on white like
// print, whatever the theme; under it what to do and where the app is.
func (m *model) viewLink(W, H int) string {
	if W < 4 || H < 2 {
		return ""
	}
	// the code to type by hand, whole: cut into lines rather than with an ellipsis
	code := []string{stDim.Render(T("link.code"))}
	for rest := linkURL(m.cfg); rest != ""; {
		end := min(W-2, len(rest))
		code = append(code, stText.Render(rest[:end]))
		rest = rest[end:]
	}
	text := []string{
		stA.Bold(true).Render(spaced(T("link.title"), 1)),
		stText.Render(trunc(T("link.scan"), W-2)),
		stDim.Render(trunc(T("link.sameNet"), W-2)),
		stDim.Render(T("link.apk")+" ") + stB.Render(trunc(linkRepo, W-20)),
	}
	text = append(text, code...)
	if hint, cmd := linkFirewallHint(); cmd != "" {
		text = append(text, stDim.Render(hint+" ")+stPlay.Render(trunc(cmd, W-lipgloss.Width(hint)-3)))
	} else {
		text = append(text, stDim.Render(trunc(hint, W-2)))
	}
	if m.cfg.LinkPhone != "" {
		text = append(text, stDim.Render(trunc(Tf("link.one", m.cfg.LinkPhoneName), W-2)))
	}
	if len(linkAddrs()) == 0 {
		text = append(text, stPlay.Render(trunc(errMsg(T("link.noNet")), W-2)))
	}
	footer := []string{stDim.Render(trunc(Tf("link.close", "O"), W-2))}
	if m.linkNotice != "" {
		footer = append(footer, stPlay.Render(trunc(m.linkNotice, W-2)))
	}
	text = append(text, footer...)
	short := append(append([]string{text[0]}, code...), footer...) // a small window keeps the code, not the words

	var qr []string
	type try struct {
		lvl   qrcode.RecoveryLevel
		text  []string
		quiet int
	}
	for _, t := range []try{{qrcode.Medium, text, 2}, {qrcode.Low, text, 2}, {qrcode.Low, short, 2}, {qrcode.Low, short, 1}} {
		q, err := qrcode.New(linkURL(m.cfg), t.lvl)
		if err != nil {
			continue
		}
		q.DisableBorder = true
		if qr = qrLines(q.Bitmap(), W, H-len(t.text)-1, t.quiet); qr != nil {
			text = t.text
			break
		}
	}
	var lines []string
	if qr == nil {
		lines = append(lines, stPlay.Render(errMsg(T("link.small"))), "")
		text = short
	} else {
		lines = append(lines, qr...)
		lines = append(lines, "")
	}
	lines = append(lines, text...)
	top := max(0, (H-len(lines))/2)
	out := make([]string, 0, H)
	for i := 0; i < top; i++ {
		out = append(out, "")
	}
	for _, l := range lines {
		out = append(out, strings.Repeat(" ", max(0, (W-lipgloss.Width(l))/2))+l)
	}
	for len(out) < H {
		out = append(out, "")
	}
	return strings.Join(out[:H], "\n")
}

// showLinkQR (O on the pairing screen): the code as a big picture in its own window, for
// a small terminal or a camera that will not read the cells
func (m *model) showLinkQR() {
	m.linkNotice = ""
	if err := m.openLinkImage(); err != nil {
		m.linkNotice = T("link.qrError")
	}
}

// openLinkImage writes the QR code as a 512 px PNG into the data folder (removed when the
// pairing screen closes) and opens it in the system's picture viewer
func (m *model) openLinkImage() error {
	png, err := qrcode.Encode(linkURL(m.cfg), qrcode.Medium, 512)
	if err != nil {
		return err
	}
	path := filepath.Join(dataDir(), "pairing-qr.png")
	if err := os.WriteFile(path, png, 0o600); err != nil {
		return err
	}
	m.linkImage = path
	return openImage(path)
}

// openImage: the picture in the system's viewer (swapped in tests)
var openImage = func(path string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", path)
	case "darwin":
		command = exec.Command("open", path)
	default:
		command = exec.Command("xdg-open", path)
	}
	if err := command.Start(); err != nil {
		return err
	}
	go command.Wait()
	return nil
}

// qrLines draws the code with a white margin of quiet modules at the largest scale that
// fits w×h cells: scale s = s×2 columns and s rows per module (square on screen);
// at "half" scale two modules share a row (half blocks). nil = does not fit.
func qrLines(bm [][]bool, w, h, quiet int) []string {
	n := len(bm) + 2*quiet
	at := func(x, y int) bool { // true = dark
		x, y = x-quiet, y-quiet
		return x >= 0 && y >= 0 && y < len(bm) && x < len(bm) && bm[y][x]
	}
	const white, black = "\x1b[48;2;255;255;255m", "\x1b[48;2;0;0;0m"
	if s := min((w-1)/(2*n), h/n); s >= 1 { // whole cells per module
		var out []string
		for y := 0; y < n; y++ {
			var b strings.Builder
			for x := 0; x < n; x++ {
				if at(x, y) {
					b.WriteString(black)
				} else {
					b.WriteString(white)
				}
				b.WriteString(strings.Repeat(" ", 2*s))
			}
			b.WriteString("\x1b[0m")
			for i := 0; i < s; i++ {
				out = append(out, b.String())
			}
		}
		return out
	}
	if n > w-1 || (n+1)/2 > h { // one column per module, two modules per row
		return nil
	}
	var out []string
	for y := 0; y < n; y += 2 {
		var b strings.Builder
		for x := 0; x < n; x++ {
			top, bot := at(x, y), y+1 < n && at(x, y+1)
			fg, bg := "255;255;255", "255;255;255"
			if top {
				fg = "0;0;0"
			}
			if bot {
				bg = "0;0;0"
			}
			b.WriteString("\x1b[38;2;" + fg + ";48;2;" + bg + "m▀")
		}
		b.WriteString("\x1b[0m")
		out = append(out, b.String())
	}
	return out
}
