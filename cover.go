package main

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	_ "golang.org/x/image/webp"
)

// Cover is a small NxN RGB texture (N=48 -> ~7KB). Rendering samples it
// with a perspective "card flip" around the vertical axis.
const texN = 48

type Cover struct {
	n  int
	px [][3]uint8
}

func newCover(n int) *Cover { return &Cover{n: n, px: make([][3]uint8, n*n)} }

func fetchCover(u string) (*Cover, error) { return fetchCoverN(u, texN) }

func fetchCoverN(u string, n int) (*Cover, error) {
	req, _ := http.NewRequest("GET", subsonicResolve(u), nil)
	req.Header.Set("User-Agent", ua)
	resp, err := httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	img, _, err := image.Decode(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	return coverFromImageN(img, n), nil
}

func coverFromImage(img image.Image) *Cover { return coverFromImageN(img, texN) }

// center-crop to square and box-downsample to texN x texN
func coverFromImageN(img image.Image, texN int) *Cover {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	x0 := b.Min.X + (b.Dx()-side)/2
	y0 := b.Min.Y + (b.Dy()-side)/2
	c := newCover(texN)
	for ty := 0; ty < texN; ty++ {
		for tx := 0; tx < texN; tx++ {
			sx0, sx1 := x0+tx*side/texN, x0+(tx+1)*side/texN
			sy0, sy1 := y0+ty*side/texN, y0+(ty+1)*side/texN
			var r, g, bl, n uint32
			step := max(1, (sx1-sx0)/4)
			for y := sy0; y < max(sy1, sy0+1); y += step {
				for x := sx0; x < max(sx1, sx0+1); x += step {
					cr, cg, cb, _ := img.At(x, y).RGBA()
					r += cr >> 8
					g += cg >> 8
					bl += cb >> 8
					n++
				}
			}
			if n > 0 {
				c.px[ty*texN+tx] = [3]uint8{uint8(r / n), uint8(g / n), uint8(bl / n)}
			}
		}
	}
	return c
}

// defaultCover: iridescent Y2K compact disc
func defaultCover() *Cover {
	c := newCover(texN)
	h := float64(texN-1) / 2
	for y := 0; y < texN; y++ {
		for x := 0; x < texN; x++ {
			dx, dy := (float64(x)-h)/h, (float64(y)-h)/h
			r := math.Hypot(dx, dy)
			var col [3]uint8
			switch {
			case r > 1.0:
				col = [3]uint8{0, 0, 0}
			case r < 0.13:
				col = [3]uint8{0, 0, 0}
			case r < 0.3:
				col = [3]uint8{200, 210, 225}
			default:
				a := math.Atan2(dy, dx)
				hue := math.Mod(a*2/math.Pi+r*1.6+4, 1)
				cr, cg, cb := hsv(hue, 0.55, 0.65+0.35*math.Abs(math.Cos(a*2)))
				col = [3]uint8{cr, cg, cb}
			}
			c.px[y*texN+x] = col
		}
	}
	return c
}

func hsv(h, s, v float64) (uint8, uint8, uint8) {
	i := math.Floor(h * 6)
	f := h*6 - i
	p, q, t := v*(1-s), v*(1-f*s), v*(1-(1-f)*s)
	var r, g, b float64
	switch int(i) % 6 {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	return uint8(r * 255), uint8(g * 255), uint8(b * 255)
}

const ramp = " .:-=+*#%@"

var coverBack = [3]float64{120, 110, 190}

// Render draws the cover rotated by angle (radians) around the vertical axis
// into w x h terminal cells. mode 0 = colored ASCII, 1 = half-blocks (hi-res).
func (c *Cover) Render(angle float64, w, h, mode int) string {
	var sb strings.Builder
	sb.Grow(w * h * 22)
	cos, sin := math.Cos(angle), math.Sin(angle)
	const d = 3.2 // camera distance -> perspective strength
	back := cos < 0
	shade := 0.35 + 0.65*math.Abs(cos)
	glint := math.Mod(angle/(2*math.Pi)*3, 1)*3.2 - 1.6 // chrome highlight sweep

	sub := 1
	if mode >= 1 {
		sub = 2
	}
	rows := h * sub
	n := c.n
	texel := func(x, y float64) (float64, float64, float64) {
		p := c.px[int((y+1)/2*float64(n-1)+0.5)*n+int((x+1)/2*float64(n-1)+0.5)]
		return float64(p[0]), float64(p[1]), float64(p[2])
	}
	// returns pixel color for sub-pixel screen coords; ok=false -> empty
	at := func(fcol, frow float64) (r, g, b float64, ok bool) {
		sx := fcol/float64(w)*2 - 1
		sy := frow/float64(rows)*2 - 1
		den := d*cos + sx*sin
		if math.Abs(den) < 1e-4 {
			return
		}
		x := sx * d / den
		if x < -1 || x > 1 {
			return
		}
		s := d / (d - x*sin)
		y := sy / s
		if y < -1 || y > 1 {
			return
		}
		r, g, b = texel(x, y)
		k := shade
		if back { // back side: mirrored, dark magenta tint
			k *= 0.45
			r, g, b = r*0.4+coverBack[0]*0.6, g*0.4+coverBack[1]*0.6, b*0.4+coverBack[2]*0.6
		}
		if gl := 1 - math.Abs((x+y*0.5)-glint)*2.2; gl > 0 && !back {
			r, g, b = r+gl*120, g+gl*120, b+gl*140
		}
		return clamp(r * k), clamp(g * k), clamp(b * k), true
	}
	sample := func(col, row int) (r, g, b float64, ok bool) {
		return at(float64(col)+0.5, float64(row)+0.5)
	}

	last := ""
	setFg := func(r, g, b float64, bg bool) {
		var code string
		if bg {
			code = "\x1b[48;2;"
		} else {
			code = "\x1b[38;2;"
		}
		code += strconv.Itoa(int(r)) + ";" + strconv.Itoa(int(g)) + ";" + strconv.Itoa(int(b)) + "m"
		sb.WriteString(code)
	}
	for row := 0; row < h; row++ {
		last = ""
		for col := 0; col < w; col++ {
			if mode == 0 {
				r, g, b, ok := sample(col, row)
				if !ok {
					if last != "sp" {
						sb.WriteString("\x1b[0m")
						last = "sp"
					}
					sb.WriteByte(' ')
					continue
				}
				lum := (0.3*r + 0.59*g + 0.11*b) / 255
				ch := ramp[min(len(ramp)-1, 1+int(lum*float64(len(ramp)-1)))]
				// boost saturation so ASCII glyphs read colorful on dark bg
				m := max(r, g, b)
				if m > 0 {
					f := math.Min(255/m, 1.8)
					r, g, b = clamp(r*f), clamp(g*f), clamp(b*f)
				}
				setFg(r, g, b, false)
				last = "c"
				sb.WriteByte(ch)
			} else {
				r1, g1, b1, ok1 := sample(col, row*2)
				r2, g2, b2, ok2 := sample(col, row*2+1)
				sb.WriteString("\x1b[0m")
				switch {
				case !ok1 && !ok2:
					sb.WriteByte(' ')
				case ok1 && ok2:
					setFg(r1, g1, b1, false)
					setFg(r2, g2, b2, true)
					sb.WriteString("▀")
				case ok1:
					setFg(r1, g1, b1, false)
					sb.WriteString("▀")
				default:
					setFg(r2, g2, b2, false)
					sb.WriteString("▄")
				}
			}
		}
		sb.WriteString("\x1b[0m")
		if row < h-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

// RenderFlat draws the cover straight-on with half-blocks (list headers),
// each sub-pixel averaged over its area of the texture
func (c *Cover) RenderFlat(w, h int) string {
	var sb strings.Builder
	sb.Grow(w * h * 40)
	n, rows := c.n, h*2
	area := func(col, row int) (r, g, b int) {
		x0, x1 := col*n/w, (col+1)*n/w
		y0, y1 := row*n/rows, (row+1)*n/rows
		x1, y1 = max(x1, x0+1), max(y1, y0+1)
		var cnt int
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				p := c.px[y*n+x]
				r, g, b, cnt = r+int(p[0]), g+int(p[1]), b+int(p[2]), cnt+1
			}
		}
		return r / cnt, g / cnt, b / cnt
	}
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			r1, g1, b1 := area(col, row*2)
			r2, g2, b2 := area(col, row*2+1)
			sb.WriteString("\x1b[38;2;" + strconv.Itoa(r1) + ";" + strconv.Itoa(g1) + ";" + strconv.Itoa(b1) +
				";48;2;" + strconv.Itoa(r2) + ";" + strconv.Itoa(g2) + ";" + strconv.Itoa(b2) + "m▀")
		}
		sb.WriteString("\x1b[0m")
		if row < h-1 {
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}
