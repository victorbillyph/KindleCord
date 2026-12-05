package display

import (
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	_ "golang.org/x/image/webp"
	"log"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/golang/freetype"
	"github.com/golang/freetype/truetype"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/math/fixed"
)

// Display is an offscreen 8bpp grayscale renderer that blits to the Kindle
// framebuffer (/dev/fb0) and triggers e-ink refresh via fbink.
type Display struct {
	// Logical drawing size (what the app sees).
	Width  int
	Height int

	// Physical framebuffer parameters.
	PhysW    int
	PhysH    int
	Stride   int
	BPP      int
	Rotation int

	Buf    []uint8 // logical 8bpp buffer, len = Width*Height
	fb     *os.File
	fbMem  []byte // mmap'd framebuffer (physical)
	fbink  string
	sim    bool
	dirty  bool

	regular *truetype.Font
	bold    *truetype.Font
}

const (
	// Common fbink locations on Kindle.
	fbinkDefault = "/mnt/us/extensions/KindleCord/bin/fbink"
)

var fbinkPaths = []string{
	"/mnt/us/extensions/KindleCord/bin/fbink",
	"/mnt/us/extensions/KindleCord/fbink",
	"/mnt/us/koreader/fbink",
	"./bin/fbink",
	"./fbink",
}

func findFbink() string {
	for _, p := range fbinkPaths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// detectFbinkState asks fbink for view size and rotation. This is the most
// reliable source on Kindle because fbink knows the panel quirks.
func detectFbinkState(fbink string) (w, h, rota int, ok bool) {
	if fbink == "" {
		return 0, 0, 0, false
	}
	out, err := exec.Command(fbink, "-e").Output()
	if err != nil {
		return 0, 0, 0, false
	}
	s := string(out)
	get := func(key string) (int, bool) {
		// format: key=value; or key='value'
		idx := strings.Index(s, key+"=")
		if idx < 0 {
			return 0, false
		}
		rest := s[idx+len(key)+1:]
		end := strings.IndexAny(rest, ";\n\r")
		if end < 0 {
			end = len(rest)
		}
		v := strings.Trim(strings.TrimSpace(rest[:end]), "'\"")
		n, err := strconv.Atoi(v)
		if err != nil {
			return 0, false
		}
		return n, true
	}
	vw, ok1 := get("viewWidth")
	vh, ok2 := get("viewHeight")
	rota, _ = get("currentRota")
	if ok1 && ok2 && vw > 0 && vh > 0 {
		return vw, vh, rota, true
	}
	// fallback to screenWidth/screenHeight
	sw, ok1 := get("screenWidth")
	sh, ok2 := get("screenHeight")
	if ok1 && ok2 && sw > 0 && sh > 0 {
		return sw, sh, rota, true
	}
	return 0, 0, 0, false
}

func New() *Display {
	physW, physH, stride, bpp, rot := detectFB()
	d := &Display{
		PhysW:    physW,
		PhysH:    physH,
		Stride:   stride,
		BPP:      bpp,
		Rotation: rot,
		fbink:    findFbink(),
	}

	// Prefer fbink-reported view size/rotation (most reliable on Kindle).
	if vw, vh, rr, ok := detectFbinkState(d.fbink); ok {
		d.Width, d.Height, d.Rotation = vw, vh, rr
		log.Printf("[DISPLAY] fbink state: view=%dx%d rota=%d", vw, vh, rr)
	} else {
		// Logical size: for rotation 90/270 the visible screen is swapped.
		if rot == 1 || rot == 3 {
			d.Width = physH
			d.Height = physW
		} else {
			d.Width = physW
			d.Height = physH
		}
	}
	// If detection failed or gave nonsense, fall back to known PW3 portrait.
	if d.Width <= 0 || d.Height <= 0 {
		d.Width, d.Height = 1072, 1448
		d.PhysW, d.PhysH, d.Stride, d.BPP, d.Rotation = 1072, 1448, 1088, 8, 3
	}

	d.Buf = make([]uint8, d.Width*d.Height)
	for i := range d.Buf {
		d.Buf[i] = 0xFF
	}

	var err error
	d.regular, err = freetype.ParseFont(goregular.TTF)
	if err != nil {
		log.Printf("[DISPLAY] parse regular font: %v", err)
	}
	d.bold, err = freetype.ParseFont(gobold.TTF)
	if err != nil {
		log.Printf("[DISPLAY] parse bold font: %v", err)
	}

	// Try to open framebuffer for direct rendering.
	if f, err := os.OpenFile("/dev/fb0", os.O_RDWR, 0); err == nil {
		d.fb = f
		log.Printf("[DISPLAY] /dev/fb0 opened (stride=%d bpp=%d)", d.Stride, d.BPP)
	} else {
		d.sim = true
		log.Printf("[DISPLAY] /dev/fb0 not available, sim mode")
	}

	log.Printf("[DISPLAY] logical=%dx%d phys=%dx%d stride=%d bpp=%d rot=%d fbink=%s sim=%v",
		d.Width, d.Height, d.PhysW, d.PhysH, d.Stride, d.BPP, d.Rotation, d.fbink, d.sim)
	return d
}

func (d *Display) Close() {
	if d.fb != nil {
		_ = d.fb.Close()
		d.fb = nil
	}
}

func (d *Display) IsSim() bool { return d.sim }

// ---------- framebuffer detection ----------

func detectFB() (w, h, stride, bpp, rot int) {
	w, h, stride, bpp, rot = 1072, 1448, 1088, 8, 0

	// Try ioctl first.
	if ww, hh, ss, rr, ok := getFbSizeIoctl(); ok {
		w, h, stride, rot = ww, hh, ss, rr
	} else {
		// sysfs fallback
		if data, err := os.ReadFile("/sys/class/graphics/fb0/virtual_size"); err == nil {
			parts := strings.Split(strings.TrimSpace(string(data)), ",")
			if len(parts) == 2 {
				if v, err := strconv.Atoi(parts[0]); err == nil {
					w = v
				}
				if v, err := strconv.Atoi(parts[1]); err == nil {
					h = v
				}
			}
		}
	}
	if data, err := os.ReadFile("/sys/class/graphics/fb0/stride"); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && v > 0 {
			stride = v
		}
	}
	if data, err := os.ReadFile("/sys/class/graphics/fb0/bits_per_pixel"); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && v > 0 {
			bpp = v
		}
	}
	// rotation from sysfs (if present)
	for _, p := range []string{"/sys/class/graphics/fb0/rotate", "/sys/class/graphics/fb0/rotation"} {
		if data, err := os.ReadFile(p); err == nil {
			if v, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
				rot = v
				break
			}
		}
	}
	if stride <= 0 {
		stride = w * bpp / 8
	}
	return
}

func getFbSizeIoctl() (w, h, stride, rotate int, ok bool) {
	f, err := os.OpenFile("/dev/fb0", os.O_RDONLY, 0)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	defer f.Close()
	var info [160]byte
	const FBIOGET_VSCREENINFO = 0x4600
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), FBIOGET_VSCREENINFO, uintptr(unsafe.Pointer(&info[0])))
	if errno != 0 {
		return 0, 0, 0, 0, false
	}
	le := func(off int) int {
		return int(info[off]) | int(info[off+1])<<8 | int(info[off+2])<<16 | int(info[off+3])<<24
	}
	w = le(0)
	h = le(4)
	_ = le(8) // xres_virtual
	_ = le(12)
	bppBits := le(24)
	// stride/line_length is in finfo, but vinfo gives us xres/bpp; compute fallback
	stride = le(16) // sometimes line_length lands differently; safer to use sysfs
	rotate = le(132) // rotate field in mxcfb/kindle vinfo variant
	_ = bppBits
	// On standard fb_var_screeninfo, rotate is not at 132. We'll read sysfs for rotate.
	// But xres/yres are reliable.
	if w > 0 && h > 0 && w < 10000 && h < 10000 {
		// If stride looks bogus, compute from xres
		if stride <= 0 || stride < w {
			stride = w
		}
		// get real stride from sysfs
		if data, err := os.ReadFile("/sys/class/graphics/fb0/stride"); err == nil {
			if v, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && v > 0 {
				stride = v
			}
		}
		// get rotate from sysfs
		rotate = 0
		for _, p := range []string{"/sys/class/graphics/fb0/rotate", "/sys/class/graphics/fb0/rotation"} {
			if data, err := os.ReadFile(p); err == nil {
				if v, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
					rotate = v
					break
				}
			}
		}
		return w, h, stride, rotate, true
	}
	return 0, 0, 0, 0, false
}

// ---------- buffer primitives ----------

func (d *Display) Clear(color uint8) {
	for i := range d.Buf {
		d.Buf[i] = color
	}
	d.dirty = true
}

func (d *Display) SetPixel(x, y int, color uint8) {
	if x < 0 || x >= d.Width || y < 0 || y >= d.Height {
		return
	}
	d.Buf[y*d.Width+x] = color
	d.dirty = true
}

func (d *Display) GetPixel(x, y int) uint8 {
	if x < 0 || x >= d.Width || y < 0 || y >= d.Height {
		return 0xFF
	}
	return d.Buf[y*d.Width+x]
}

func (d *Display) blendPixel(x, y int, color uint8, alpha float64) {
	if x < 0 || x >= d.Width || y < 0 || y >= d.Height {
		return
	}
	if alpha <= 0 {
		return
	}
	if alpha >= 1 {
		d.Buf[y*d.Width+x] = color
		return
	}
	i := y*d.Width + x
	bg := float64(d.Buf[i])
	fg := float64(color)
	d.Buf[i] = uint8(bg*(1-alpha) + fg*alpha + 0.5)
}

func (d *Display) FillRect(x, y, w, h int, color uint8) {
	if w <= 0 || h <= 0 {
		return
	}
	x0 := max(0, x)
	y0 := max(0, y)
	x1 := min(d.Width, x+w)
	y1 := min(d.Height, y+h)
	for yy := y0; yy < y1; yy++ {
		row := yy * d.Width
		for xx := x0; xx < x1; xx++ {
			d.Buf[row+xx] = color
		}
	}
	d.dirty = true
}

func (d *Display) HLine(x, y, w int, color uint8) { d.FillRect(x, y, w, 1, color) }
func (d *Display) VLine(x, y, h int, color uint8) { d.FillRect(x, y, 1, h, color) }

func (d *Display) Rect(x, y, w, h int, color uint8, thickness int) {
	for t := 0; t < thickness; t++ {
		d.HLine(x+t, y+t, w-2*t, color)
		d.HLine(x+t, y+h-1-t, w-2*t, color)
		d.VLine(x+t, y+t, h-2*t, color)
		d.VLine(x+w-1-t, y+t, h-2*t, color)
	}
}

// FillRoundRect draws a filled rounded rectangle with anti-aliased edges.
func (d *Display) FillRoundRect(x, y, w, h, r int, color uint8) {
	if w <= 0 || h <= 0 {
		return
	}
	if r <= 0 {
		d.FillRect(x, y, w, h, color)
		return
	}
	r = min(r, min(w/2, h/2))

	// Fast path: fill center rectangles.
	d.FillRect(x+r, y, w-2*r, h, color)     // middle vertical strip
	d.FillRect(x, y+r, r, h-2*r, color)     // left strip
	d.FillRect(x+w-r, y+r, r, h-2*r, color) // right strip

	// Corners with AA.
	for dy := 0; dy < r; dy++ {
		for dx := 0; dx < r; dx++ {
			// distance from corner circle center
			fx := float64(r-1-dx) + 0.5
			fy := float64(r-1-dy) + 0.5
			dist := math.Sqrt(fx*fx + fy*fy)
			alpha := coverage(dist, float64(r))
			if alpha <= 0 {
				continue
			}
			// top-left
			d.blendPixel(x+dx, y+dy, color, alpha)
			// top-right
			d.blendPixel(x+w-1-dx, y+dy, color, alpha)
			// bottom-left
			d.blendPixel(x+dx, y+h-1-dy, color, alpha)
			// bottom-right
			d.blendPixel(x+w-1-dx, y+h-1-dy, color, alpha)
		}
	}
	d.dirty = true
}

// DrawRoundRect draws an anti-aliased rounded rectangle outline.
func (d *Display) DrawRoundRect(x, y, w, h, r, thickness int, color uint8) {
	if thickness <= 0 {
		thickness = 1
	}
	// Outer filled rounded rect then punch inner.
	// Simple approach: draw outer, then draw inner with background-like approach is wrong.
	// Instead draw ring by sampling distance.
	if r <= 0 {
		d.Rect(x, y, w, h, color, thickness)
		return
	}
	r = min(r, min(w/2, h/2))
	innerR := max(0, r-thickness)

	// Straight edges
	d.FillRect(x+r, y, w-2*r, thickness, color)               // top
	d.FillRect(x+r, y+h-thickness, w-2*r, thickness, color)   // bottom
	d.FillRect(x, y+r, thickness, h-2*r, color)               // left
	d.FillRect(x+w-thickness, y+r, thickness, h-2*r, color)   // right

	// Corner rings
	for dy := 0; dy < r; dy++ {
		for dx := 0; dx < r; dx++ {
			fx := float64(r-1-dx) + 0.5
			fy := float64(r-1-dy) + 0.5
			dist := math.Sqrt(fx*fx + fy*fy)
			outerA := coverage(dist, float64(r))
			innerA := 0.0
			if innerR > 0 {
				innerA = coverage(dist, float64(innerR))
			}
			a := outerA - innerA
			if a <= 0 {
				continue
			}
			d.blendPixel(x+dx, y+dy, color, a)
			d.blendPixel(x+w-1-dx, y+dy, color, a)
			d.blendPixel(x+dx, y+h-1-dy, color, a)
			d.blendPixel(x+w-1-dx, y+h-1-dy, color, a)
		}
	}
	d.dirty = true
}

// coverage returns 0..1 coverage for a pixel at distance dist from circle center with radius r.
func coverage(dist, r float64) float64 {
	// 1px AA band
	if dist <= r-0.5 {
		return 1
	}
	if dist >= r+0.5 {
		return 0
	}
	return (r + 0.5 - dist)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ---------- text rendering (AA) ----------

type FontStyle int

const (
	FontRegular FontStyle = iota
	FontBold
)

type TextMetrics struct {
	Width  int
	Height int
}

// DrawText renders anti-aliased UTF-8 text at top-left (x,y) with the given
// font size (points) and grayscale color. Returns advance width in pixels.
func (d *Display) DrawText(x, y int, text string, size float64, col uint8, style FontStyle) int {
	if text == "" || d.regular == nil {
		return 0
	}
	face := d.face(size, style)
	// Draw into an image then blit into buffer for proper AA blending.
	// Measure first.
	width := d.MeasureText(text, size, style)
	if width <= 0 {
		width = len([]rune(text)) * int(size*0.6)
	}
	height := int(size*1.6) + 4
	img := image.NewRGBA(image.Rect(0, 0, width+4, height))
	// Fill with transparent (we'll only use alpha).
	// Actually draw with src color; we'll blend by alpha.
	c := freetype.NewContext()
	c.SetDPI(72)
	c.SetFont(d.fontFor(style))
	c.SetFontSize(size)
	c.SetClip(img.Bounds())
	c.SetDst(img)
	c.SetSrc(image.NewUniform(color.RGBA{R: col, G: col, B: col, A: 255}))
	c.SetHinting(xfont.HintingFull)

	// Baseline
	ascent := face.Metrics().Ascent.Ceil()
	pt := freetype.Pt(0, ascent+1)
	_, err := c.DrawString(text, pt)
	if err != nil {
		log.Printf("[DISPLAY] DrawString: %v", err)
	}

	// Blit AA pixels into buffer.
	bounds := img.Bounds()
	for iy := bounds.Min.Y; iy < bounds.Max.Y; iy++ {
		dy := y + iy
		if dy < 0 || dy >= d.Height {
			continue
		}
		for ix := bounds.Min.X; ix < bounds.Max.X; ix++ {
			dx := x + ix
			if dx < 0 || dx >= d.Width {
				continue
			}
			r, _, _, a := img.At(ix, iy).RGBA()
			if a == 0 {
				continue
			}
			alpha := float64(a) / 65535.0
			// foreground is col; blend over existing
			d.blendPixel(dx, dy, uint8(r>>8), alpha)
		}
	}
	d.dirty = true
	return width
}

// DrawTextCentered draws text centered within (x, y, w, h).
func (d *Display) DrawTextCentered(x, y, w, h int, text string, size float64, col uint8, style FontStyle) {
	tw := d.MeasureText(text, size, style)
	ascent := int(size * 0.9)
	th := int(size * 1.2)
	tx := x + (w-tw)/2
	ty := y + (h-th)/2 + ascent
	// Our DrawText takes top-left y, so adjust
	ty = y + (h-int(size*1.3))/2
	d.DrawText(tx, ty, text, size, col, style)
}

func (d *Display) fontFor(style FontStyle) *truetype.Font {
	if style == FontBold && d.bold != nil {
		return d.bold
	}
	return d.regular
}

func (d *Display) face(size float64, style FontStyle) xfont.Face {
	f := d.fontFor(style)
	return truetype.NewFace(f, &truetype.Options{
		Size:    size,
		DPI:     72,
		Hinting: xfont.HintingFull,
	})
}

func (d *Display) MeasureText(text string, size float64, style FontStyle) int {
	if text == "" || d.regular == nil {
		return 0
	}
	face := d.face(size, style)
	defer face.Close()
	width := 0
	prev := rune(-1)
	for _, r := range text {
		if prev >= 0 {
			width += face.Kern(prev, r).Ceil()
		}
		aw, ok := face.GlyphAdvance(r)
		if !ok {
			aw, _ = face.GlyphAdvance('?')
		}
		width += aw.Ceil()
		prev = r
	}
	return width
}

// LineHeight returns a sensible line height for size.
func (d *Display) LineHeight(size float64) int {
	return int(size*1.5) + 2
}

// WrapText splits text into lines that fit within maxWidth pixels.
func (d *Display) WrapText(text string, size float64, style FontStyle, maxWidth int) []string {
	if maxWidth <= 0 {
		return []string{text}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := ""
	for _, w := range words {
		cand := w
		if cur != "" {
			cand = cur + " " + w
		}
		if d.MeasureText(cand, size, style) <= maxWidth || cur == "" {
			cur = cand
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// ---------- flush to framebuffer ----------

// Flush writes the logical buffer to /dev/fb0 (with rotation mapping) and
// triggers an e-ink refresh via fbink.
func (d *Display) Flush() {
	d.FlushFull()
}

func (d *Display) FlushFull() {
	if d.sim || d.fb == nil {
		d.dirty = false
		return
	}
	d.blitToFB(0, 0, d.Width, d.Height)
	d.refresh(0, 0, d.Width, d.Height, true)
	d.dirty = false
}

// FlushRegion blits a logical region and refreshes it.
func (d *Display) FlushRegion(x, y, w, h int) {
	if d.sim || d.fb == nil {
		d.dirty = false
		return
	}
	// clamp
	if x < 0 {
		w += x
		x = 0
	}
	if y < 0 {
		h += y
		y = 0
	}
	if x+w > d.Width {
		w = d.Width - x
	}
	if y+h > d.Height {
		h = d.Height - y
	}
	if w <= 0 || h <= 0 {
		return
	}
	d.blitToFB(x, y, w, h)
	d.refresh(x, y, w, h, false)
	d.dirty = false
}

func (d *Display) blitToFB(x, y, w, h int) {
	if d.fb == nil {
		return
	}
	// Build a physical buffer line-by-line for the region and WriteAt.
	// For simplicity/correctness on rotation we map per pixel.
	// Full-screen on PW3 is ~1.5MB - fast enough in practice for one flush.
	// Optimize: when identity mapping and full width, write whole rows.
	if d.Width == d.PhysW && d.Height == d.PhysH && d.Rotation == 0 || (d.Width == d.PhysW && d.Height == d.PhysH) {
		// identity mapping
		for ly := y; ly < y+h; ly++ {
			if ly < 0 || ly >= d.Height {
				continue
			}
			x0 := x
			x2 := x + w
			if x0 < 0 {
				x0 = 0
			}
			if x2 > d.Width {
				x2 = d.Width
			}
			if x0 >= x2 {
				continue
			}
			off := int64(ly*d.Stride + x0)
			row := d.Buf[ly*d.Width+x0 : ly*d.Width+x2]
			_, _ = d.fb.WriteAt(row, off)
		}
		return
	}
	// Fallback: per-pixel mapping (rotation cases)
	for ly := y; ly < y+h; ly++ {
		for lx := x; lx < x+w; lx++ {
			px, py := d.logicalToPhysical(lx, ly)
			if px < 0 || px >= d.PhysW || py < 0 || py >= d.PhysH {
				continue
			}
			off := int64(py*d.Stride + px)
			_, _ = d.fb.WriteAt([]byte{d.Buf[ly*d.Width+lx]}, off)
		}
	}
}

func (d *Display) logicalToPhysical(lx, ly int) (int, int) {
	// When logical size matches physical size, the buffer is already in the
	// panel's native orientation (common on PW3 where fbink reports rota=3
	// but rotationMap is {0,0,0,0}). Writing identity is correct.
	if d.Width == d.PhysW && d.Height == d.PhysH {
		return lx, ly
	}
	switch d.Rotation {
	case 0:
		return lx, ly
	case 1: // 90 CW
		return d.PhysW - 1 - ly, lx
	case 2: // 180
		return d.PhysW - 1 - lx, d.PhysH - 1 - ly
	case 3: // 270 CW / 90 CCW
		return ly, d.PhysH - 1 - lx
	default:
		return lx, ly
	}
}

func (d *Display) refresh(x, y, w, h int, full bool) {
	if d.fbink == "" {
		return
	}
	if full {
		_ = exec.Command(d.fbink, "-q", "-s", "-f", "-W", "GC16").Run()
		return
	}
	// region refresh: map logical rect to physical rect
	// For simplicity, do a full refresh on small screens/updates.
	_ = exec.Command(d.fbink, "-q", "-s", "-W", "GC16").Run()
}

// Refresh forces a full e-ink refresh (useful to clear ghosting).
func (d *Display) Refresh() {
	d.FlushFull()
}

// DrawImageCircle draws an image scaled to size x size, clipped to a circle.
// It converts to grayscale for the e-ink display.
func (d *Display) DrawImageCircle(x, y, size int, img image.Image) {
	if img == nil || size <= 0 {
		return
	}
	// Scale to size x size.
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Over, nil)

	r := float64(size) / 2
	cx := r - 0.5
	cy := r - 0.5
	for iy := 0; iy < size; iy++ {
		for ix := 0; ix < size; ix++ {
			dx := float64(ix) - cx
			dy := float64(iy) - cy
			dist := math.Sqrt(dx*dx + dy*dy)
			alpha := coverage(dist, r)
			if alpha <= 0 {
				continue
			}
			c := dst.RGBAAt(ix, iy)
			// luminance
			gray := uint8((299*int(c.R) + 587*int(c.G) + 114*int(c.B) + 500) / 1000)
			// blend edge against existing bg
			a := alpha * (float64(c.A) / 255.0)
			d.blendPixel(x+ix, y+iy, gray, a)
		}
	}
	d.dirty = true
}

// DrawImageRounded draws an image scaled to w x h with rounded corners.
func (d *Display) DrawImageRounded(x, y, w, h, radius int, img image.Image) {
	if img == nil || w <= 0 || h <= 0 {
		return
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Over, nil)
	radius = min(radius, min(w/2, h/2))
	for iy := 0; iy < h; iy++ {
		for ix := 0; ix < w; ix++ {
			if !insideRoundRect(ix, iy, w, h, radius) {
				continue
			}
			c := dst.RGBAAt(ix, iy)
			gray := uint8((299*int(c.R) + 587*int(c.G) + 114*int(c.B) + 500) / 1000)
			a := float64(c.A) / 255.0
			d.blendPixel(x+ix, y+iy, gray, a)
		}
	}
	d.dirty = true
}

// DrawImageScaled draws an image scaled to w x h (no rounding).
func (d *Display) DrawImageScaled(x, y, w, h int, img image.Image) {
	if img == nil || w <= 0 || h <= 0 {
		return
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Over, nil)
	for iy := 0; iy < h; iy++ {
		for ix := 0; ix < w; ix++ {
			c := dst.RGBAAt(ix, iy)
			gray := uint8((299*int(c.R) + 587*int(c.G) + 114*int(c.B) + 500) / 1000)
			a := float64(c.A) / 255.0
			if a <= 0 {
				continue
			}
			d.blendPixel(x+ix, y+iy, gray, a)
		}
	}
	d.dirty = true
}

func insideRoundRect(x, y, w, h, r int) bool {
	if r <= 0 {
		return x >= 0 && x < w && y >= 0 && y < h
	}
	if (x >= r && x < w-r) || (y >= r && y < h-r) {
		return x >= 0 && x < w && y >= 0 && y < h
	}
	// corner
	cx := r
	cy := r
	if x >= w-r {
		cx = w - 1 - r
	}
	if y >= h-r {
		cy = h - 1 - r
	}
	dx := float64(x - cx)
	dy := float64(y - cy)
	return dx*dx+dy*dy <= float64(r*r)
}

var _ = fixed.I(0)
