package main

import (
	"math"
	"strconv"
	"strings"
)

// RenderVinyl draws a vinyl record seen from above, spinning in its plane:
// black grooves with a fixed light sheen, the cover as the round center
// label (it turns with the record), a thin accent ring. pulse (0…1) makes the
// record breathe with the beat. w×h cells, half-blocks.
func (c *Cover) RenderVinyl(angle float64, w, h int, pulse float64) string {
	rows := h * 2
	cx, cy := float64(w)/2, float64(rows)/2
	R := math.Min(cx, cy) * (0.96 + 0.04*pulse)
	cos, sin := math.Cos(-angle), math.Sin(-angle)
	const label = 0.5
	n := c.n
	sample := func(col, row int) (r, g, b float64, ok bool) {
		dx := (float64(col) + 0.5 - cx) / R
		dy := (float64(row) + 0.5 - cy) / R
		d := math.Hypot(dx, dy)
		switch {
		case d > 1:
			return 0, 0, 0, false
		case d < 0.035: // spindle hole
			return 0, 0, 0, false
		case d < label:
			u, v := (dx*cos-dy*sin)/label, (dx*sin+dy*cos)/label
			tx := int((u+1)/2*float64(n-1) + 0.5)
			ty := int((v+1)/2*float64(n-1) + 0.5)
			p := c.px[max(0, min(n-1, ty))*n+max(0, min(n-1, tx))]
			k := 1 - 0.25*math.Pow(d/label, 6) // slightly darker towards the edge
			return float64(p[0]) * k, float64(p[1]) * k, float64(p[2]) * k, true
		case d < label+1.6/R: // accent ring around the label
			return th.A[0] * 0.85, th.A[1] * 0.85, th.A[2] * 0.85, true
		}
		// grooves: one clean ring every two sub-pixels (finer ones would only shimmer)
		base := 14.0
		if int(d*R/2)%2 == 0 {
			base = 26
		}
		if d > 1-1.2/R {
			base = 48 // rim
		}
		theta := math.Atan2(dy, dx)
		sheen := math.Pow(math.Abs(math.Cos(theta-0.75)), 10) * (0.55 + 0.45*pulse)
		return base + sheen*th.B[0]*0.5, base + sheen*th.B[1]*0.5, base + 6 + sheen*th.B[2]*0.5, true
	}
	var sb strings.Builder
	sb.Grow(w * h * 40)
	col3 := func(bg bool, r, g, b float64) {
		if bg {
			sb.WriteString("\x1b[48;2;")
		} else {
			sb.WriteString("\x1b[38;2;")
		}
		sb.WriteString(strconv.Itoa(int(clamp(r))) + ";" + strconv.Itoa(int(clamp(g))) + ";" + strconv.Itoa(int(clamp(b))) + "m")
	}
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			r1, g1, b1, ok1 := sample(col, row*2)
			r2, g2, b2, ok2 := sample(col, row*2+1)
			sb.WriteString("\x1b[0m")
			switch {
			case !ok1 && !ok2:
				sb.WriteByte(' ')
			case ok1 && ok2:
				col3(false, r1, g1, b1)
				col3(true, r2, g2, b2)
				sb.WriteString("▀")
			case ok1:
				col3(false, r1, g1, b1)
				sb.WriteString("▀")
			default:
				col3(false, r2, g2, b2)
				sb.WriteString("▄")
			}
		}
		sb.WriteString("\x1b[0m")
		if row < h-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}
