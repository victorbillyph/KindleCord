package ui

import (
	"image"
	"strings"
	"sync"

	"kindlecord/internal/display"
)

const (
	SidebarW        = 84
	ContextSidebarW = 220
	HeaderH         = 52

	BGSidebar  = 0x2E
	BGContext  = 0xEA
	BGContent  = 0xF5
	BGHeader   = 0x1E
	BGSelected = 0x4A
	BGIcon     = 0x3A
	BGDM       = 0x58
	BGCard     = 0xFF
	BGCardAlt  = 0xF8
	BGBtn      = 0x2A
	BGBtnSoft  = 0xE8

	FGWhite  = 0xFF
	FGBlack  = 0x12
	FGMuted  = 0x7A
	FGBorder = 0xD0
	FGLine   = 0xCC

	SizeTitle = 24
	SizeBody  = 18
	SizeSmall = 14
	SizeIcon  = 22
)

func trunc(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

type Component interface {
	Render(d *display.Display)
	Tap(x, y int) bool
	Contains(x, y int) bool
}

// ---------- Sidebar ----------

type Sidebar struct {
	Servers         []string
	ServerIcons     []image.Image // same order as Servers; nil = fallback letter
	SelectedDM      bool
	ServerIdx       int
	OnDMClick       func()
	OnServerClick   func(idx int)
	OnUpdateClick   func()
	OnSettingsClick func()
	contentH        int
	scroll          int
}

const (
	sbIconSize = 46
	sbIconGap  = 12
	sbPadX     = (SidebarW - sbIconSize) / 2
	sbTopY     = 14
)

func (s *Sidebar) serverTop() int { return 126 }

func (s *Sidebar) Render(d *display.Display) {
	h := s.contentH
	if h <= 0 {
		h = d.Height
	}
	// background
	d.FillRect(0, 0, SidebarW, h, BGSidebar)

	// settings gear
	settingsY := sbTopY
	s.drawGearIcon(d, sbPadX, settingsY, sbIconSize)

	// DM icon
	dmY := settingsY + sbIconSize + sbIconGap
	dmBg := uint8(BGDM)
	if s.SelectedDM {
		d.FillRoundRect(sbPadX-3, dmY-3, sbIconSize+6, sbIconSize+6, (sbIconSize+6)/2, BGSelected)
	}
	s.drawCircleIcon(d, sbPadX, dmY, sbIconSize, dmBg, "D")

	// divider
	d.FillRoundRect(SidebarW/2-16, dmY+sbIconSize+10, 32, 2, 1, 0x55)

	// server icons
	start := s.serverTop()
	maxVisible := (h - start - 60) / (sbIconSize + sbIconGap)
	if maxVisible < 1 {
		maxVisible = 1
	}
	maxScroll := len(s.Servers) - maxVisible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if s.scroll > maxScroll {
		s.scroll = maxScroll
	}
	if s.scroll < 0 {
		s.scroll = 0
	}

	for i := s.scroll; i < len(s.Servers); i++ {
		row := i - s.scroll
		y := start + row*(sbIconSize+sbIconGap)
		if y+sbIconSize > h-50 {
			break
		}
		if !s.SelectedDM && s.ServerIdx == i {
			d.FillRoundRect(sbPadX-3, y-3, sbIconSize+6, sbIconSize+6, (sbIconSize+6)/2, BGSelected)
			d.FillRoundRect(3, y+8, 4, sbIconSize-16, 2, FGWhite)
		}

		// Try server icon image, fallback to letter.
		drawn := false
		if i < len(s.ServerIcons) && s.ServerIcons[i] != nil {
			d.DrawImageCircle(sbPadX, y, sbIconSize, s.ServerIcons[i])
			// subtle ring
			d.DrawRoundRect(sbPadX, y, sbIconSize, sbIconSize, sbIconSize/2, 1, 0x66)
			drawn = true
		}
		if !drawn {
			letter := "?"
			name := strings.TrimSpace(s.Servers[i])
			if name != "" {
				r := []rune(name)
				letter = strings.ToUpper(string(r[:1]))
			}
			s.drawCircleIcon(d, sbPadX, y, sbIconSize, BGIcon, letter)
		}
	}

	// scroll hints
	if s.scroll > 0 {
		d.DrawTextCentered(0, start-16, SidebarW, 14, "▲", 12, FGWhite, display.FontRegular)
	}
	if s.scroll+maxVisible < len(s.Servers) {
		d.DrawTextCentered(0, h-52, SidebarW, 14, "▼", 12, FGWhite, display.FontRegular)
	}

	// update icon at bottom
	uy := h - sbIconSize - 12
	s.drawCircleIcon(d, sbPadX, uy, sbIconSize, 0x44, "U")
}

func (s *Sidebar) drawCircleIcon(d *display.Display, x, y, size int, bg uint8, label string) {
	r := size / 2
	d.FillRoundRect(x, y, size, size, r, bg)
	// center text
	tw := d.MeasureText(label, SizeIcon, display.FontBold)
	ascent := SizeIcon * 85 / 100
	tx := x + (size-tw)/2
	ty := y + (size-ascent)/2 - 2
	d.DrawText(tx, ty, label, SizeIcon, FGWhite, display.FontBold)
}

func (s *Sidebar) drawGearIcon(d *display.Display, x, y, size int) {
	// base circle
	d.FillRoundRect(x, y, size, size, size/2, BGIcon)
	cx := x + size/2
	cy := y + size/2
	outer := size/2 - 8
	inner := size/2 - 14
	// teeth (8)
	toothW := 6
	toothH := 6
	for i := 0; i < 4; i++ {
		// cardinal teeth
		switch i {
		case 0: // top
			d.FillRoundRect(cx-toothW/2, cy-outer-toothH/2, toothW, toothH, 2, FGWhite)
		case 1: // bottom
			d.FillRoundRect(cx-toothW/2, cy+outer-toothH/2, toothW, toothH, 2, FGWhite)
		case 2: // left
			d.FillRoundRect(cx-outer-toothH/2, cy-toothW/2, toothH, toothW, 2, FGWhite)
		case 3: // right
			d.FillRoundRect(cx+outer-toothH/2, cy-toothW/2, toothH, toothW, 2, FGWhite)
		}
	}
	// diagonal teeth
	diag := int(float64(outer) * 0.72)
	for _, p := range [][2]int{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		d.FillRoundRect(cx+p[0]*diag-3, cy+p[1]*diag-3, 6, 6, 2, FGWhite)
	}
	// gear body ring
	d.FillRoundRect(cx-outer, cy-outer, outer*2, outer*2, outer, FGWhite)
	// inner hole
	hole := inner
	d.FillRoundRect(cx-hole, cy-hole, hole*2, hole*2, hole, BGIcon)
	// center dot
	dot := 3
	d.FillRoundRect(cx-dot, cy-dot, dot*2, dot*2, dot, FGWhite)
}

func (s *Sidebar) HandleTouch(x, y int) {
	if x >= SidebarW {
		return
	}
	settingsY := sbTopY
	dmY := settingsY + sbIconSize + sbIconGap
	// settings
	if y >= settingsY && y <= settingsY+sbIconSize {
		if s.OnSettingsClick != nil {
			s.OnSettingsClick()
		}
		return
	}
	// dm
	if y >= dmY && y <= dmY+sbIconSize {
		if s.OnDMClick != nil {
			s.OnDMClick()
		}
		return
	}

	start := s.serverTop()
	h := s.contentH
	maxVisible := (h - start - 60) / (sbIconSize + sbIconGap)
	if maxVisible < 1 {
		maxVisible = 1
	}
	maxScroll := len(s.Servers) - maxVisible
	if maxScroll < 0 {
		maxScroll = 0
	}

	// scroll zones
	if y >= start-16 && y < start && s.scroll > 0 {
		s.scroll--
		return
	}
	if y >= h-52 && y < h-40 && s.scroll < maxScroll {
		s.scroll++
		return
	}

	// update
	uy := h - sbIconSize - 12
	if y >= uy && y <= uy+sbIconSize {
		if s.OnUpdateClick != nil {
			s.OnUpdateClick()
		}
		return
	}

	for i := s.scroll; i < len(s.Servers); i++ {
		row := i - s.scroll
		iy := start + row*(sbIconSize+sbIconGap)
		if iy+sbIconSize > h-50 {
			break
		}
		if y >= iy && y <= iy+sbIconSize {
			if s.OnServerClick != nil {
				s.OnServerClick(i)
			}
			return
		}
	}
}

// ---------- Context Sidebar (second sidebar) ----------

type ContextItem struct {
	ID    string
	Label string
	Icon  image.Image
	Kind  string // "dm" or "channel"
}

type ContextSidebar struct {
	Title    string
	Items    []ContextItem
	Selected int
	OnSelect func(idx int)
	scroll   int
}

func (c *ContextSidebar) Render(d *display.Display) {
	x := SidebarW
	y0 := 0
	h := d.Height
	d.FillRect(x, y0, ContextSidebarW, h, BGContext)
	// border line
	d.FillRect(x+ContextSidebarW-1, 0, 1, h, 0xD8)

	// title
	d.FillRect(x, 0, ContextSidebarW, HeaderH, 0xDD)
	d.DrawText(x+12, 14, trunc(c.Title, 18), 18, FGBlack, display.FontBold)

	listY := HeaderH + 10
	itemH := 52
	gap := 6
	visible := (h - listY - 16) / (itemH + gap)
	if visible < 1 {
		visible = 1
	}
	maxScroll := len(c.Items) - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if c.scroll > maxScroll {
		c.scroll = maxScroll
	}
	if c.scroll < 0 {
		c.scroll = 0
	}
	if c.Selected >= 0 && c.Selected < c.scroll {
		c.scroll = c.Selected
	}
	if c.Selected >= c.scroll+visible {
		c.scroll = c.Selected - visible + 1
	}

	// scroll up hint
	if c.scroll > 0 {
		d.DrawTextCentered(x, listY-2, ContextSidebarW, 12, "▲", 10, FGMuted, display.FontRegular)
	}

	end := c.scroll + visible
	if end > len(c.Items) {
		end = len(c.Items)
	}
	yy := listY
	for i := c.scroll; i < end; i++ {
		it := c.Items[i]
		selected := i == c.Selected
		bg := uint8(BGCard)
		border := uint8(0xD5)
		if selected {
			bg = 0xDC
			border = 0xA8
		}
		d.FillRoundRect(x+8, yy, ContextSidebarW-16, itemH, 10, border)
		d.FillRoundRect(x+9, yy+1, ContextSidebarW-18, itemH-2, 9, bg)

		if it.Kind == "dm" {
			// avatar circle
			ax := x + 16
			ay := yy + (itemH-34)/2
			if it.Icon != nil {
				d.DrawImageCircle(ax, ay, 34, it.Icon)
				d.DrawRoundRect(ax, ay, 34, 34, 17, 1, 0xAA)
			} else {
				d.FillRoundRect(ax, ay, 34, 34, 17, BGDM)
				initial := "?"
				r := []rune(strings.TrimSpace(it.Label))
				if len(r) > 0 {
					initial = strings.ToUpper(string(r[:1]))
				}
				d.DrawTextCentered(ax, ay, 34, 34, initial, 14, FGWhite, display.FontBold)
			}
			d.DrawText(x+58, yy+16, trunc(it.Label, 14), 15, FGBlack, display.FontRegular)
		} else {
			// channel
			prefix := "#"
			d.DrawText(x+18, yy+15, prefix, 18, FGMuted, display.FontBold)
			d.DrawText(x+36, yy+16, trunc(strings.TrimPrefix(it.Label, "#"), 14), 15, FGBlack, display.FontRegular)
		}
		yy += itemH + gap
	}

	if end < len(c.Items) {
		d.DrawTextCentered(x, h-18, ContextSidebarW, 12, "▼", 10, FGMuted, display.FontRegular)
	}
}



func (c *ContextSidebar) HandleTouchWithHeight(x, y, screenH int) bool {
	if x < SidebarW || x >= SidebarW+ContextSidebarW {
		return false
	}
	listY := HeaderH + 10
	itemH := 52
	gap := 6
	visible := (screenH - listY - 16) / (itemH + gap)
	if visible < 1 {
		visible = 1
	}
	maxScroll := len(c.Items) - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if c.scroll > maxScroll {
		c.scroll = maxScroll
	}
	if y < HeaderH {
		return false
	}
	if c.scroll > 0 && y >= listY-2 && y < listY+12 {
		c.scroll--
		return true
	}
	end := c.scroll + visible
	if end > len(c.Items) {
		end = len(c.Items)
	}
	if end < len(c.Items) && y >= screenH-20 {
		c.scroll++
		return true
	}
	yy := listY
	for i := c.scroll; i < end; i++ {
		if y >= yy && y < yy+itemH {
			c.Selected = i
			if c.OnSelect != nil {
				c.OnSelect(i)
			}
			return true
		}
		yy += itemH + gap
	}
	return false
}

// ---------- Basic components ----------

type Button struct {
	X, Y, W, H int
	Text       string
	OnTap      func()
	Primary    bool
}

func NewButton(x, y int, text string, cb func()) *Button {
	w := len([]rune(text))*11 + 36
	if w < 100 {
		w = 100
	}
	return &Button{X: x, Y: y, W: w, H: 44, Text: text, OnTap: cb, Primary: true}
}

func (b *Button) Render(d *display.Display) {
	bg := uint8(BGBtn)
	fg := uint8(FGWhite)
	if !b.Primary {
		bg = uint8(BGBtnSoft)
		fg = uint8(FGBlack)
		d.FillRoundRect(b.X, b.Y, b.W, b.H, 12, FGBorder)
		d.FillRoundRect(b.X+1, b.Y+1, b.W-2, b.H-2, 11, bg)
	} else {
		d.FillRoundRect(b.X, b.Y, b.W, b.H, 12, bg)
	}
	d.DrawTextCentered(b.X, b.Y, b.W, b.H, b.Text, SizeBody, fg, display.FontBold)
}
func (b *Button) Contains(x, y int) bool { return x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H }
func (b *Button) Tap(x, y int) bool {
	if b.Contains(x, y) && b.OnTap != nil {
		b.OnTap()
		return true
	}
	return false
}

type Label struct {
	X, Y  int
	Text  string
	Size  float64
	Color uint8
	Bold  bool
}

func NewLabel(x, y int, text string, size int, fg uint8) *Label {
	sz := float64(size)
	if sz <= 0 {
		sz = SizeBody
	}
	// map old pixel-size style to point-ish sizes for smoother look
	switch size {
	case 28:
		sz = 26
	case 24:
		sz = 22
	case 22:
		sz = 20
	case 18:
		sz = 15
	}
	return &Label{X: x, Y: y, Text: text, Size: sz, Color: fg}
}
func (l *Label) Render(d *display.Display) {
	style := display.FontRegular
	if l.Bold {
		style = display.FontBold
	}
	d.DrawText(l.X, l.Y, l.Text, l.Size, l.Color, style)
}
func (l *Label) Contains(x, y int) bool { return false }
func (l *Label) Tap(x, y int) bool      { return false }

type ListItem struct {
	X, Y, W, H int
	Text       string
	Size       float64
	FG, BG     uint8
	Callback   func()
}

func NewListItem(x, y, w, h int, text string, fg, bg uint8, cb func()) *ListItem {
	return &ListItem{X: x, Y: y, W: w, H: h, Text: text, Size: 18, FG: fg, BG: bg, Callback: cb}
}
func (li *ListItem) Render(d *display.Display) {
	bg := li.BG
	if bg == BGContent {
		bg = uint8(BGCard)
	}
	d.FillRoundRect(li.X, li.Y, li.W, li.H, 10, FGBorder)
	d.FillRoundRect(li.X+1, li.Y+1, li.W-2, li.H-2, 9, bg)
	// subtle left accent
	d.FillRoundRect(li.X+10, li.Y+12, 4, li.H-24, 2, 0xC8)
	d.DrawText(li.X+24, li.Y+(li.H-int(li.Size))/2-2, trunc(li.Text, 60), li.Size, li.FG, display.FontRegular)
}
func (li *ListItem) Contains(x, y int) bool {
	return x >= li.X && x < li.X+li.W && y >= li.Y && y < li.Y+li.H
}
func (li *ListItem) Tap(x, y int) bool {
	if li.Contains(x, y) && li.Callback != nil {
		li.Callback()
		return true
	}
	return false
}

// ---------- App / Screen ----------

type App struct {
	mu      sync.Mutex
	Display *display.Display
	Screens map[string]Screen
	Current string
	Running bool
}

type Screen interface {
	SetApp(a *App)
	Render(d *display.Display)
	OnTouch(x, y int) bool
	OnShow(args map[string]interface{})
}

func NewApp(d *display.Display) *App {
	return &App{Display: d, Screens: make(map[string]Screen), Running: true}
}
func (a *App) Add(name string, s Screen) { s.SetApp(a); a.Screens[name] = s }
func (a *App) Show(name string, args map[string]interface{}) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Current = name
	scr := a.Screens[name]
	if scr != nil {
		scr.OnShow(args)
		scr.Render(a.Display)
	}
}
func (a *App) Touch(x, y int) {
	a.mu.Lock()
	if a.Current == "" {
		a.mu.Unlock()
		return
	}
	scr := a.Screens[a.Current]
	a.mu.Unlock()
	if scr != nil && scr.OnTouch(x, y) {
		a.mu.Lock()
		scr.Render(a.Display)
		a.mu.Unlock()
	}
}
func (a *App) Stop() { a.Running = false }

func (a *App) Redraw() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Current == "" {
		return
	}
	scr := a.Screens[a.Current]
	if scr != nil {
		scr.Render(a.Display)
	}
}

func (a *App) UpdateMessageAssets(avatars map[string]image.Image, media map[string][]image.Image, pending map[string]int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	scr, ok := a.Screens["messages"].(*MessageScreen)
	if !ok || a.Current != "messages" {
		return
	}
	if scr.AvatarImgs == nil {
		scr.AvatarImgs = map[string]image.Image{}
	}
	if scr.MediaImgs == nil {
		scr.MediaImgs = map[string][]image.Image{}
	}
	for k, v := range avatars {
		scr.AvatarImgs[k] = v
	}
	for k, v := range media {
		scr.MediaImgs[k] = v
	}
	scr.MediaPending = pending
	scr.Render(a.Display)
}

// ---------- LoginScreen ----------

type LoginScreen struct {
	App      *App
	URL      string
	SSHInfo  string
	OnQuit   func()
	OnFinish func()
	page     int
	items    []Component
}

func NewLoginScreen(url string, onQuit func()) *LoginScreen {
	return &LoginScreen{URL: url, OnQuit: onQuit}
}
func (s *LoginScreen) SetApp(a *App) { s.App = a }
func (s *LoginScreen) OnShow(args map[string]interface{}) {
	if v, ok := args["url"].(string); ok {
		s.URL = v
	}
	if v, ok := args["ssh_info"].(string); ok {
		s.SSHInfo = v
	}
	if v, ok := args["on_quit"].(func()); ok {
		s.OnQuit = v
	}
	if v, ok := args["on_finish"].(func()); ok {
		s.OnFinish = v
	}
	if v, ok := args["page"].(int); ok {
		s.page = v
	}
	s.build()
}
func (s *LoginScreen) build() {
	d := s.App.Display
	s.items = nil
	urlStr := s.URL
	if urlStr == "" {
		urlStr = "http://0.0.0.0:8080"
	}
	contentX := SidebarW + 20
	cardX := contentX
	cardY := 80
	cardW := d.Width - contentX - 24
	cardH := d.Height - cardY - 100
	_ = cardW
	_ = cardH
	switch s.page {
	case 0:
		s.items = append(s.items, NewLabel(cardX, 110, "Welcome to KindleCord", 28, FGBlack))
		s.items = append(s.items, NewLabel(cardX, 160, "A smooth Discord client for your Kindle.", 20, FGMuted))
		s.items = append(s.items, NewLabel(cardX, 210, "Browse servers, channels and read messages", 18, FGBlack))
		s.items = append(s.items, NewLabel(cardX, 236, "with a cleaner, rounded interface.", 18, FGBlack))
		s.items = append(s.items, NewButton(contentX+20, d.Height-80, "Next  →", func() { s.page = 1; s.build() }))
	case 1:
		s.items = append(s.items, NewLabel(cardX, 100, "Connect your Discord", 28, FGBlack))
		s.items = append(s.items, NewLabel(cardX, 145, "Open this URL on your phone/computer:", 18, FGMuted))
		s.items = append(s.items, NewLabel(cardX, 185, urlStr, 22, FGBlack))
		y := 235
		if s.SSHInfo != "" {
			s.items = append(s.items, NewLabel(cardX, y, "SSH (optional):", 16, FGMuted))
			s.items = append(s.items, NewLabel(cardX, y+24, s.SSHInfo, 15, FGBlack))
			y += 70
		}
		s.items = append(s.items, NewLabel(cardX, y, "Paste your Discord token and tap Log in.", 18, FGBlack))
		s.items = append(s.items, NewLabel(cardX, y+30, "Waiting for token...", 16, FGMuted))
		s.items = append(s.items, NewButton(contentX+20, d.Height-80, "← Back", func() { s.page = 0; s.build() }))
		b := NewButton(contentX+160, d.Height-80, "Next  →", func() { s.page = 2; s.build() })
		s.items = append(s.items, b)
	case 2:
		s.items = append(s.items, NewLabel(cardX, 130, "All set!", 28, FGBlack))
		s.items = append(s.items, NewLabel(cardX, 180, "Token received successfully.", 20, FGBlack))
		s.items = append(s.items, NewLabel(cardX, 214, "Tap below to start using KindleCord.", 18, FGMuted))
		s.items = append(s.items, NewButton(contentX+20, d.Height-80, "Finish setup", func() {
			if s.OnFinish != nil {
				s.OnFinish()
			}
		}))
	}
}
func (s *LoginScreen) Render(d *display.Display) {
	d.Clear(BGContent)
	d.FillRect(0, 0, d.Width, HeaderH, BGHeader)
	d.DrawText(20, 12, "KindleCord", 28, FGWhite, display.FontBold)

	// decorative rounded card behind content
	cardX := SidebarW + 10
	cardY := 72
	cardW := d.Width - cardX - 16
	cardH := d.Height - cardY - 96
	d.FillRoundRect(cardX, cardY, cardW, cardH, 18, FGBorder)
	d.FillRoundRect(cardX+1, cardY+1, cardW-2, cardH-2, 17, BGCard)

	for _, c := range s.items {
		c.Render(d)
	}
	d.Flush()
}
func (s *LoginScreen) OnTouch(x, y int) bool {
	for _, c := range s.items {
		if c.Tap(x, y) {
			return true
		}
	}
	return false
}

// ---------- HomeScreen ----------

type HomeScreen struct {
	App        *App
	Sidebar    Sidebar
	Context    ContextSidebar
	Title      string
	Items      []*ListItem
	OnBack     func()
	scroll     int
	TotalItems int
}

func NewHomeScreen() *HomeScreen { return &HomeScreen{} }
func (s *HomeScreen) SetApp(a *App) { s.App = a }
func (s *HomeScreen) OnShow(args map[string]interface{}) {
	if v, ok := args["servers"].([]string); ok {
		s.Sidebar.Servers = v
	}
	if v, ok := args["server_icons"].([]image.Image); ok {
		s.Sidebar.ServerIcons = v
	}
	if v, ok := args["selected_dm"].(bool); ok {
		s.Sidebar.SelectedDM = v
	}
	if v, ok := args["server_idx"].(int); ok {
		s.Sidebar.ServerIdx = v
	}
	if v, ok := args["on_dm_click"].(func()); ok {
		s.Sidebar.OnDMClick = v
	}
	if v, ok := args["on_server_click"].(func(int)); ok {
		s.Sidebar.OnServerClick = v
	}
	if v, ok := args["on_update_click"].(func()); ok {
		s.Sidebar.OnUpdateClick = v
	}
	if v, ok := args["on_settings_click"].(func()); ok {
		s.Sidebar.OnSettingsClick = v
	}
	if v, ok := args["title"].(string); ok {
		s.Title = v
	}
	// Context sidebar (second column)
	if v, ok := args["context_title"].(string); ok {
		s.Context.Title = v
	}
	if v, ok := args["context_items"].([]ContextItem); ok {
		s.Context.Items = v
		s.Context.scroll = 0
		s.Context.Selected = -1
	}
	if v, ok := args["context_selected"].(int); ok {
		s.Context.Selected = v
	}
	if v, ok := args["on_context_select"].(func(int)); ok {
		s.Context.OnSelect = v
	}
	// Legacy content list fallback
	if v, ok := args["items"].([]string); ok {
		s.Items = nil
		for _, item := range v {
			s.Items = append(s.Items, NewListItem(0, 0, 0, 0, item, FGBlack, BGContent, nil))
		}
	} else {
		s.Items = nil
	}
	if v, ok := args["on_select"].(func(int)); ok {
		for i := range s.Items {
			idx := i
			s.Items[i].Callback = func() { v(idx) }
		}
	}
	if v, ok := args["on_back"].(func()); ok {
		s.OnBack = v
	}
	s.scroll = 0
	s.TotalItems = len(s.Items)
}
func (s *HomeScreen) Render(d *display.Display) {
	d.Clear(BGContent)
	s.Sidebar.contentH = d.Height
	s.Sidebar.Render(d)

	hasContext := len(s.Context.Items) > 0 || s.Context.Title != ""

	if hasContext {
		s.Context.Render(d)
		d.FillRect(SidebarW+ContextSidebarW, 0, d.Width-(SidebarW+ContextSidebarW), HeaderH, BGHeader)
		d.DrawText(SidebarW+ContextSidebarW+18, 12, trunc(s.Title, 30), 26, FGWhite, display.FontBold)

		// content placeholder
		cx := SidebarW + ContextSidebarW + 20
		cy := HeaderH + 30
		cw := d.Width - cx - 20
		d.FillRoundRect(cx, cy, cw, 120, 16, FGBorder)
		d.FillRoundRect(cx+1, cy+1, cw-2, 118, 15, BGCard)
		msg := "Select a conversation"
		if !s.Sidebar.SelectedDM {
			msg = "Select a channel"
		}
		d.DrawTextCentered(cx, cy, cw, 120, msg, 20, FGMuted, display.FontRegular)
		d.Flush()
		return
	}

	// Legacy list rendering (fallback)
	d.FillRect(SidebarW, 0, d.Width-SidebarW, HeaderH, BGHeader)
	d.DrawText(SidebarW+18, 12, trunc(s.Title, 40), 26, FGWhite, display.FontBold)

	contentX := SidebarW + 14
	contentW := d.Width - contentX - 14
	startY := HeaderH + 14
	itemH := 54
	gap := 8
	visible := (d.Height - startY - 24) / (itemH + gap)
	if visible < 1 {
		visible = 1
	}
	if s.scroll > 0 {
		d.FillRoundRect(contentX, startY, contentW, 34, 10, 0xEE)
		d.DrawTextCentered(contentX, startY, contentW, 34, "▲  Scroll up", 14, FGMuted, display.FontRegular)
		startY += 42
		visible = (d.Height - startY - 24) / (itemH + gap)
		if visible < 1 {
			visible = 1
		}
	}
	end := s.scroll + visible
	if end > len(s.Items) {
		end = len(s.Items)
	}
	y := startY
	for i := s.scroll; i < end; i++ {
		it := s.Items[i]
		it.X, it.Y, it.W, it.H = contentX, y, contentW, itemH
		it.Render(d)
		y += itemH + gap
	}
	if end < len(s.Items) {
		downY := d.Height - 44
		d.FillRoundRect(contentX, downY, contentW, 34, 10, 0xEE)
		d.DrawTextCentered(contentX, downY, contentW, 34, "▼  Scroll down", 14, FGMuted, display.FontRegular)
	}
	d.Flush()
}
func (s *HomeScreen) OnTouch(x, y int) bool {
	if x < SidebarW {
		s.Sidebar.HandleTouch(x, y)
		return true
	}
	hasContext := len(s.Context.Items) > 0 || s.Context.Title != ""
	if hasContext {
		if x < SidebarW+ContextSidebarW {
			return s.Context.HandleTouchWithHeight(x, y, s.App.Display.Height)
		}
		// content area tap - nothing for now
		return false
	}

	// Legacy list handling
	if y < HeaderH {
		if s.OnBack != nil {
			s.OnBack()
		}
		return false
	}
	d := s.App.Display
	contentX := SidebarW + 14
	contentW := d.Width - contentX - 14
	startY := HeaderH + 14
	itemH := 54
	gap := 8
	visible := (d.Height - startY - 24) / (itemH + gap)
	if visible < 1 {
		visible = 1
	}
	if s.scroll > 0 && y >= startY && y < startY+34 {
		s.scroll--
		return true
	}
	if s.scroll > 0 {
		startY += 42
		visible = (d.Height - startY - 24) / (itemH + gap)
		if visible < 1 {
			visible = 1
		}
	}
	end := s.scroll + visible
	if end > len(s.Items) {
		end = len(s.Items)
	}
	if end < len(s.Items) {
		downY := d.Height - 44
		if y >= downY && y <= downY+34 {
			s.scroll++
			return true
		}
	}
	yy := startY
	for i := s.scroll; i < end; i++ {
		if y >= yy && y < yy+itemH && x >= contentX && x < contentX+contentW {
			if s.Items[i].Callback != nil {
				s.Items[i].Callback()
				return false
			}
		}
		yy += itemH + gap
	}
	return false
}

// ---------- MessageScreen ----------

type MessageScreen struct {
	App          *App
	Sidebar      Sidebar
	Context      ContextSidebar
	Title        string
	Messages     []map[string]interface{}
	AvatarImgs   map[string]image.Image   // key: author ID
	MediaImgs    map[string][]image.Image // key: message ID
	MediaPending map[string]int           // key: message ID -> expected media count
	OnBack       func()
	scroll       int
}

func NewMessageScreen() *MessageScreen { return &MessageScreen{} }
func (s *MessageScreen) SetApp(a *App) { s.App = a }
func (s *MessageScreen) OnShow(args map[string]interface{}) {
	if v, ok := args["servers"].([]string); ok {
		s.Sidebar.Servers = v
	}
	if v, ok := args["server_icons"].([]image.Image); ok {
		s.Sidebar.ServerIcons = v
	}
	if v, ok := args["context_title"].(string); ok {
		s.Context.Title = v
	}
	if v, ok := args["context_items"].([]ContextItem); ok {
		s.Context.Items = v
	}
	if v, ok := args["context_selected"].(int); ok {
		s.Context.Selected = v
	}
	if v, ok := args["on_context_select"].(func(int)); ok {
		s.Context.OnSelect = v
	}
	if v, ok := args["avatar_imgs"].(map[string]image.Image); ok {
		s.AvatarImgs = v
	} else {
		s.AvatarImgs = map[string]image.Image{}
	}
	if v, ok := args["media_imgs"].(map[string][]image.Image); ok {
		s.MediaImgs = v
	} else {
		s.MediaImgs = map[string][]image.Image{}
	}
	if v, ok := args["media_pending"].(map[string]int); ok {
		s.MediaPending = v
	} else {
		s.MediaPending = map[string]int{}
	}
	if v, ok := args["selected_dm"].(bool); ok {
		s.Sidebar.SelectedDM = v
	}
	if v, ok := args["server_idx"].(int); ok {
		s.Sidebar.ServerIdx = v
	}
	if v, ok := args["on_dm_click"].(func()); ok {
		s.Sidebar.OnDMClick = v
	}
	if v, ok := args["on_server_click"].(func(int)); ok {
		s.Sidebar.OnServerClick = v
	}
	if v, ok := args["on_update_click"].(func()); ok {
		s.Sidebar.OnUpdateClick = v
	}
	if v, ok := args["on_settings_click"].(func()); ok {
		s.Sidebar.OnSettingsClick = v
	}
	if v, ok := args["title"].(string); ok {
		s.Title = v
	}
	if v, ok := args["messages"].([]map[string]interface{}); ok {
		s.Messages = v
	}
	if v, ok := args["on_back"].(func()); ok {
		s.OnBack = v
	}
	s.scroll = 0
}

func (s *MessageScreen) msgAuthor(msg map[string]interface{}) (name, id, avatarURL string) {
	name = "Unknown"
	if a, ok := msg["author"].(map[string]interface{}); ok {
		if u, ok := a["username"].(string); ok && u != "" {
			name = u
		} else if g, ok := a["global_name"].(string); ok && g != "" {
			name = g
		}
		id, _ = a["id"].(string)
		av, _ := a["avatar"].(string)
		if id != "" && av != "" {
			avatarURL = "https://cdn.discordapp.com/avatars/" + id + "/" + av + ".png?size=64"
		}
	}
	return
}

func (s *MessageScreen) msgText(msg map[string]interface{}) string {
	content, _ := msg["content"].(string)
	content = strings.TrimSpace(strings.ReplaceAll(content, "\n", " "))
	if content == "" {
		// show attachment/embed hint
		if atts, ok := msg["attachments"].([]interface{}); ok && len(atts) > 0 {
			return "(media)"
		}
		if embeds, ok := msg["embeds"].([]interface{}); ok && len(embeds) > 0 {
			return "(embed)"
		}
		return "(no text content)"
	}
	return content
}

func (s *MessageScreen) msgMedia(msg map[string]interface{}) []image.Image {
	id, _ := msg["id"].(string)
	if id == "" || s.MediaImgs == nil {
		return nil
	}
	return s.MediaImgs[id]
}

func (s *MessageScreen) msgMediaPending(msg map[string]interface{}) int {
	id, _ := msg["id"].(string)
	if id == "" || s.MediaPending == nil {
		return 0
	}
	return s.MediaPending[id]
}

func (s *MessageScreen) msgAvatar(msg map[string]interface{}) image.Image {
	_, id, _ := s.msgAuthor(msg)
	if id == "" || s.AvatarImgs == nil {
		return nil
	}
	return s.AvatarImgs[id]
}

func (s *MessageScreen) msgCardHeight(d *display.Display, contentW int, msg map[string]interface{}) int {
	text := s.msgText(msg)
	lines := d.WrapText(text, 15, display.FontRegular, contentW-64)
	n := len(lines)
	if n < 1 {
		n = 1
	}
	if n > 2 {
		n = 2
	}
	h := 44 + n*18 + 10
	media := s.msgMedia(msg)
	pending := s.msgMediaPending(msg)
	if len(media) > 0 || pending > 0 {
		thumbH := 140
		h += thumbH + 10
	}
	if h < 86 {
		h = 86
	}
	return h
}

func (s *MessageScreen) layoutMessages(d *display.Display, contentX, contentW, y0 int) (startY int, visible int, heights []int) {
	gap := 10
	heights = make([]int, len(s.Messages))
	for i, m := range s.Messages {
		heights[i] = s.msgCardHeight(d, contentW, m)
	}
	// compute how many fit from scroll, accounting for up/down hints
	y := y0
	if s.scroll > 0 {
		y += 40 // up hint space
	}
	avail := d.Height - y - 16
	if s.scroll < 0 {
		s.scroll = 0
	}
	// visible count by fitting
	vis := 0
	used := 0
	for i := s.scroll; i < len(s.Messages); i++ {
		need := heights[i]
		if vis > 0 {
			need += gap
		}
		// reserve space for down hint if there will be more
		reserve := 0
		if i < len(s.Messages)-1 {
			reserve = 36
		}
		if used+need+reserve > avail && vis > 0 {
			break
		}
		used += need
		vis++
		if used >= avail {
			break
		}
	}
	if vis < 1 {
		vis = 1
	}
	return y, vis, heights
}

func (s *MessageScreen) Render(d *display.Display) {
	d.Clear(BGContent)
	s.Sidebar.contentH = d.Height
	s.Sidebar.Render(d)

	hasContext := len(s.Context.Items) > 0 || s.Context.Title != ""
	left := SidebarW
	if hasContext {
		s.Context.Render(d)
		left = SidebarW + ContextSidebarW
	}

	d.FillRect(left, 0, d.Width-left, HeaderH, BGHeader)
	title := s.Title
	if !s.Sidebar.SelectedDM {
		title = "#" + strings.TrimPrefix(s.Title, "#")
	}
	d.DrawText(left+18, 12, trunc(title, 28), 24, FGWhite, display.FontBold)

	contentX := left + 14
	contentW := d.Width - contentX - 14
	y0 := HeaderH + 14

	if len(s.Messages) == 0 {
		d.FillRoundRect(contentX, y0+10, contentW, 70, 14, FGBorder)
		d.FillRoundRect(contentX+1, y0+11, contentW-2, 68, 13, BGCard)
		d.DrawText(contentX+18, y0+32, "No messages here yet.", 18, FGMuted, display.FontRegular)
		d.Flush()
		return
	}

	// Clamp scroll
	if s.scroll < 0 {
		s.scroll = 0
	}
	if s.scroll >= len(s.Messages) {
		s.scroll = len(s.Messages) - 1
	}

	y, visible, heights := s.layoutMessages(d, contentX, contentW, y0)

	// up hint
	if s.scroll > 0 {
		d.FillRoundRect(contentX, y0, contentW, 32, 10, 0xEE)
		d.DrawTextCentered(contentX, y0, contentW, 32, "▲  Newer", 14, FGMuted, display.FontRegular)
	} else {
		// no up hint; layoutMessages already assumed y0
		y = y0
	}

	end := s.scroll + visible
	if end > len(s.Messages) {
		end = len(s.Messages)
	}
	// adjust y when no up hint
	if s.scroll == 0 {
		y = y0
	}

	gap := 10
	for i := s.scroll; i < end; i++ {
		msg := s.Messages[i]
		cardH := heights[i]
		bg := uint8(BGCard)
		if i%2 == 1 {
			bg = uint8(BGCardAlt)
		}
		d.FillRoundRect(contentX, y, contentW, cardH, 14, FGBorder)
		d.FillRoundRect(contentX+1, y+1, contentW-2, cardH-2, 13, bg)

		author, _, _ := s.msgAuthor(msg)
		// avatar
		av := s.msgAvatar(msg)
		ax, ay := contentX+12, y+10
		if av != nil {
			d.DrawImageCircle(ax, ay, 28, av)
			d.DrawRoundRect(ax, ay, 28, 28, 14, 1, 0xAA)
		} else {
			d.FillRoundRect(ax, ay, 28, 28, 14, BGDM)
			initial := "?"
			rr := []rune(author)
			if len(rr) > 0 {
				initial = strings.ToUpper(string(rr[:1]))
			}
			d.DrawTextCentered(ax, ay, 28, 28, initial, 14, FGWhite, display.FontBold)
		}

		d.DrawText(contentX+48, y+10, trunc(author, 28), 18, FGBlack, display.FontBold)

		text := s.msgText(msg)
		lines := d.WrapText(text, 15, display.FontRegular, contentW-64)
		maxLines := 2
		for li := 0; li < len(lines) && li < maxLines; li++ {
			txt := lines[li]
			if li == maxLines-1 && len(lines) > maxLines {
				r := []rune(txt)
				if len(r) > 3 {
					txt = string(r[:len(r)-1]) + "…"
				} else {
					txt = txt + "…"
				}
			}
			d.DrawText(contentX+48, y+38+li*18, txt, 15, 0x33, display.FontRegular)
		}

		// media thumbnails / loading placeholder
		media := s.msgMedia(msg)
		pending := s.msgMediaPending(msg)
		if len(media) > 0 || pending > 0 {
			thumbY := y + 44 + maxLines*18
			thumbH := cardH - (thumbY - y) - 10
			if thumbH < 40 {
				thumbH = 40
			}
			if len(media) > 0 {
				show := media
				if len(show) > 2 {
					show = show[:2]
				}
				gapX := 8
				slotW := (contentW - 64 - gapX*(len(show)-1)) / len(show)
				if slotW > 260 {
					slotW = 260
				}
				for mi, img := range show {
					if img == nil {
						continue
					}
					b := img.Bounds()
					iw, ih := b.Dx(), b.Dy()
					if iw <= 0 || ih <= 0 {
						continue
					}
					scaleW := slotW
					scaleH := thumbH
					ratio := float64(iw) / float64(ih)
					if float64(scaleW)/float64(scaleH) > ratio {
						scaleW = int(float64(scaleH) * ratio)
					} else {
						scaleH = int(float64(scaleW) / ratio)
					}
					if scaleW < 20 {
						scaleW = 20
					}
					if scaleH < 20 {
						scaleH = 20
					}
					tx := contentX + 48 + mi*(slotW+gapX)
					d.FillRoundRect(tx-1, thumbY-1, scaleW+2, scaleH+2, 6, 0xBB)
					d.DrawImageRounded(tx, thumbY, scaleW, scaleH, 5, img)
				}
			} else {
				// loading placeholder
				pw := 180
				if pw > contentW-80 {
					pw = contentW - 80
				}
				d.FillRoundRect(contentX+48, thumbY, pw, thumbH, 8, 0xDD)
				d.DrawRoundRect(contentX+48, thumbY, pw, thumbH, 8, 1, 0xB8)
				d.DrawTextCentered(contentX+48, thumbY, pw, thumbH, "Carregando mídia...", 14, FGMuted, display.FontRegular)
			}
		}

		y += cardH + gap
	}

	if end < len(s.Messages) {
		downY := d.Height - 42
		d.FillRoundRect(contentX, downY, contentW, 32, 10, 0xEE)
		d.DrawTextCentered(contentX, downY, contentW, 32, "▼  Older", 14, FGMuted, display.FontRegular)
	}

	d.Flush()
}

func (s *MessageScreen) OnTouch(x, y int) bool {
	if x < SidebarW {
		s.Sidebar.HandleTouch(x, y)
		return true
	}
	hasContext := len(s.Context.Items) > 0 || s.Context.Title != ""
	if hasContext && x < SidebarW+ContextSidebarW {
		return s.Context.HandleTouchWithHeight(x, y, s.App.Display.Height)
	}

	left := SidebarW
	if hasContext {
		left = SidebarW + ContextSidebarW
	}

	if y < HeaderH {
		if s.OnBack != nil {
			s.OnBack()
		}
		return false
	}
	d := s.App.Display
	contentX := left + 14
	contentW := d.Width - contentX - 14
	y0 := HeaderH + 14

	// up hint tap
	if s.scroll > 0 {
		if y >= y0 && y < y0+32 && x >= contentX && x < contentX+contentW {
			s.scroll--
			return true
		}
	}

	// compute layout same as render
	_, visible, _ := s.layoutMessages(d, contentX, contentW, y0)
	if s.scroll < 0 {
		s.scroll = 0
	}
	end := s.scroll + visible
	if end > len(s.Messages) {
		end = len(s.Messages)
	}

	// down hint tap
	if end < len(s.Messages) {
		downY := d.Height - 42
		if y >= downY && y <= downY+32 && x >= contentX && x < contentX+contentW {
			s.scroll++
			return true
		}
	}
	return false
}

// ---------- LoadingScreen ----------

type LoadingScreen struct {
	App *App
	Msg string
}

func NewLoadingScreen() *LoadingScreen { return &LoadingScreen{} }
func (s *LoadingScreen) SetApp(a *App) { s.App = a }
func (s *LoadingScreen) OnShow(args map[string]interface{}) {
	s.Msg = "Loading..."
	if v, ok := args["message"].(string); ok && v != "" {
		s.Msg = v
	}
}
func (s *LoadingScreen) Render(d *display.Display) {
	d.Clear(BGContent)
	d.FillRect(0, 0, d.Width, HeaderH, BGHeader)
	d.DrawText(20, 12, "KindleCord", 28, FGWhite, display.FontBold)
	cardW := 420
	cardH := 90
	cx := (d.Width - cardW) / 2
	cy := (d.Height-cardH)/2 - 10
	d.FillRoundRect(cx, cy, cardW, cardH, 18, FGBorder)
	d.FillRoundRect(cx+1, cy+1, cardW-2, cardH-2, 17, BGCard)
	d.DrawTextCentered(cx, cy, cardW, cardH, s.Msg, 20, FGBlack, display.FontRegular)
	d.Flush()
}
func (s *LoadingScreen) OnTouch(x, y int) bool { return false }

// ---------- Dialog ----------

type Dialog struct {
	App      *App
	Title    string
	Message  string
	OnOK     func()
	OnCancel func()
	items    []Component
}

func NewDialog(title, message string, onOK func()) *Dialog {
	return &Dialog{Title: title, Message: message, OnOK: onOK}
}
func (d2 *Dialog) SetApp(a *App) { d2.App = a }
func (d2 *Dialog) OnShow(args map[string]interface{}) {
	if v, ok := args["title"].(string); ok {
		d2.Title = v
	}
	if v, ok := args["message"].(string); ok {
		d2.Message = v
	}
	if v, ok := args["on_ok"].(func()); ok {
		d2.OnOK = v
	}
	if v, ok := args["on_cancel"].(func()); ok {
		d2.OnCancel = v
	}
	d2.build()
}
func (d2 *Dialog) build() {
	d := d2.App.Display
	d2.items = nil
	cx := SidebarW + 40
	cy := 140
	for i, line := range strings.Split(d2.Message, "\n") {
		d2.items = append(d2.items, NewLabel(cx, cy+i*28, line, 18, FGBlack))
	}
	btnY := cy + len(strings.Split(d2.Message, "\n"))*28 + 30
	if d2.OnCancel != nil {
		d2.items = append(d2.items, NewButton(cx, btnY, "Cancel", d2.OnCancel))
		d2.items = append(d2.items, NewButton(cx+140, btnY, "OK", d2.OnOK))
	} else {
		d2.items = append(d2.items, NewButton(cx, btnY, "OK", d2.OnOK))
	}
	_ = d
}
func (d2 *Dialog) Render(d *display.Display) {
	d.Clear(BGContent)
	d.FillRect(0, 0, d.Width, HeaderH, BGHeader)
	d.DrawText(20, 12, trunc(d2.Title, 40), 26, FGWhite, display.FontBold)
	cardX := SidebarW + 20
	cardY := 100
	cardW := d.Width - cardX - 30
	cardH := 220
	d.FillRoundRect(cardX, cardY, cardW, cardH, 18, FGBorder)
	d.FillRoundRect(cardX+1, cardY+1, cardW-2, cardH-2, 17, BGCard)
	for _, c := range d2.items {
		c.Render(d)
	}
	d.Flush()
}
func (d2 *Dialog) OnTouch(x, y int) bool {
	for _, c := range d2.items {
		if c.Tap(x, y) {
			return false
		}
	}
	return false
}

// ---------- ErrorScreen ----------

type ErrorScreen struct {
	App    *App
	Title  string
	Lines  []string
	OnQuit func()
	items  []Component
}

func NewErrorScreen(title string, lines []string, onQuit func()) *ErrorScreen {
	return &ErrorScreen{Title: title, Lines: lines, OnQuit: onQuit}
}
func (s *ErrorScreen) SetApp(a *App) { s.App = a }
func (s *ErrorScreen) OnShow(args map[string]interface{}) {
	if v, ok := args["title"].(string); ok {
		s.Title = v
	}
	if v, ok := args["lines"].([]string); ok {
		s.Lines = v
	}
	if v, ok := args["on_quit"].(func()); ok {
		s.OnQuit = v
	}
	s.build()
}
func (s *ErrorScreen) build() {
	d := s.App.Display
	s.items = nil
	y := 130
	for _, line := range s.Lines {
		if strings.TrimSpace(line) == "" {
			y += 14
			continue
		}
		s.items = append(s.items, NewLabel(SidebarW+40, y, line, 16, FGBlack))
		y += 26
	}
	s.items = append(s.items, NewButton(SidebarW+40, d.Height-90, "Exit", s.OnQuit))
}
func (s *ErrorScreen) Render(d *display.Display) {
	d.Clear(BGContent)
	d.FillRect(0, 0, d.Width, HeaderH, BGHeader)
	d.DrawText(20, 12, trunc(s.Title, 40), 26, FGWhite, display.FontBold)
	cardX := SidebarW + 20
	cardY := 100
	cardW := d.Width - cardX - 30
	cardH := d.Height - cardY - 120
	d.FillRoundRect(cardX, cardY, cardW, cardH, 18, FGBorder)
	d.FillRoundRect(cardX+1, cardY+1, cardW-2, cardH-2, 17, BGCard)
	for _, c := range s.items {
		c.Render(d)
	}
	d.Flush()
}
func (s *ErrorScreen) OnTouch(x, y int) bool {
	for _, c := range s.items {
		if c.Tap(x, y) {
			return false
		}
	}
	return false
}

