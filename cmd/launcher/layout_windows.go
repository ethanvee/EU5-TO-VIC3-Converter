//go:build windows

package main

import "unsafe"

// The layout of the launcher window: the place of every control for a given
// window size, in units of 1/96 inch. All of it fits a 1920x1080 screen; on
// lower ones, or with larger text, the window scrolls.

const (
	firstW     = 1360 // the first size of the inside, limited to the screen
	firstExtra = 180
	minClientW = 1080
	minClientH = 480

	margin = 16
	rowH   = 25 // edit boxes, lists and buttons
	btnW   = 84
	labelW = 128
	// listChoices is the height of a drop-down with its opened list
	listChoices = 320
)

// placeWindow gives the window its first size, limited to the work area of its
// monitor, and centres it there.
func (u *gui) placeWindow() {
	work := u.workArea()
	ww, wh := int(work.Right-work.Left), int(work.Bottom-work.Top)
	w, h := u.windowSize(u.s(firstW), u.s(u.arrange(firstW, 0, 0, true)+firstExtra))
	w, h = min(w, ww), min(h, wh)
	moveWindow(u.hwnd, int(work.Left)+(ww-w)/2, int(work.Top)+(wh-h)/2, w, h)
	// Moving the window may have put it on a monitor with another DPI.
	if d := u.windowDpi(); d != u.dpi {
		u.dpi = d
		u.makeFonts()
	}
}

func (u *gui) workArea() rect {
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	mon, _, _ := pMonitorFromWindow.Call(u.hwnd, monitorDefaultToNearest)
	if mon != 0 {
		if r, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r != 0 {
			return mi.RcWork
		}
	}
	var rc rect
	pSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&rc)), 0)
	if rc.Right <= rc.Left {
		rc = rect{0, 0, 1280, 1024}
	}
	return rc
}

// windowSize turns a client size into a window size.
func (u *gui) windowSize(cw, ch int) (int, int) {
	rc := rect{0, 0, int32(cw), int32(ch)}
	style := uintptr(wsOverlappedWindow | wsClipChildren)
	if pAdjustWindowRectExForDpi.Find() == nil {
		pAdjustWindowRectExForDpi.Call(uintptr(unsafe.Pointer(&rc)), style, 0, wsExControlParent, uintptr(u.dpi))
	} else {
		pAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rc)), style, 0, wsExControlParent)
	}
	return int(rc.Right - rc.Left), int(rc.Bottom - rc.Top)
}

// layout places the controls for the window size as it is now. Height to spare
// goes to the save games and the log; a window too low for everything gets a
// scroll bar.
func (u *gui) layout() {
	if !u.ready || u.placing {
		return
	}
	u.placing = true // the scroll bar changes the size of the inside as it comes and goes
	defer func() { u.placing = false }()
	rc := getClientRect(u.hwnd)
	if u.unscale(int(rc.Right)) < 400 || u.unscale(int(rc.Bottom)) < 200 { // minimised
		return
	}
	need := u.arrange(minClientW, 0, 0, true)
	u.contentH, u.pageH = u.s(need), int(rc.Bottom)
	u.scroll = min(u.scroll, max(u.contentH-u.pageH, 0))
	u.setScrollBar()
	extra := max(u.unscale(u.pageH)-need, 0)
	saves := min(extra*40/100, 160)
	u.arrange(u.unscale(int(getClientRect(u.hwnd).Right)), saves, extra-saves, false)
	pInvalidateRect.Call(u.hwnd, 0, 1)
}

// arrange places the controls in a client area W units wide and returns the
// height used. The save games and the log get the extra heights. With dry it
// only measures.
func (u *gui) arrange(W, extraSaves, extraLog int, dry bool) int {
	put := func(h uintptr, x, y, w, hh int) {
		if dry || h == 0 {
			return
		}
		moveWindow(h, u.s(x), u.s(y)-u.scroll, u.s(max(w, 0)), u.s(hh))
		if u.items[h] != nil {
			u.fitDropList(h)
		}
	}
	heading := func(i, x, y, w int) int {
		put(u.heads[i], x, y, w, 22)
		if !dry { // a rule only draws its two lines, whatever the scaling
			moveWindow(u.rules[i], u.s(x), u.s(y+24)-u.scroll, u.s(w), 2)
		}
		return y + 32
	}
	x0, cw := margin, W-2*margin
	y := 10
	put(u.title, x0, y, 330, 30)
	put(u.ver, x0+336, y+9, 140, 18)
	put(u.detectBtn, W-margin-160, y+1, 160, 28)
	y += 40

	// 1 Save game on the left; 2 Output mod and 3 Game folders on the right,
	// which decide the height
	half := (cw - 28) / 2
	xr := W - margin - half
	yr := heading(1, xr, y, half)
	put(u.lModName, xr, yr, labelW, rowH)
	put(u.modName, xr+labelW, yr, half-labelW, rowH)
	yr += rowH + 3
	put(u.modHint, xr+labelW, yr, half-labelW, 18)
	yr += 21
	put(u.install, xr+labelW, yr, 200, 22)
	put(u.enableV3, xr+labelW+204, yr, half-labelW-204, 22)
	yr = heading(2, xr, yr+22+10, half)
	const statusW = 92
	for _, r := range [][4]uintptr{{u.lEU5, u.eu5, u.sEU5, u.eu5Browse}, {u.lVic3, u.vic3, u.sVic3, u.vic3Browse},
		{u.lV3Mods, u.v3mods, u.sV3Mods, u.v3modsBrowse}} {
		put(r[0], xr, yr, labelW, rowH)
		put(r[1], xr+labelW, yr, half-labelW-statusW-btnW-12, rowH)
		put(r[2], xr+half-btnW-6-statusW, yr, statusW, rowH)
		put(r[3], xr+half-btnW, yr, btnW, rowH)
		yr += rowH + 6
	}
	put(u.lEU5Mod, xr, yr, labelW, rowH)
	put(u.eu5mod, xr+labelW, yr, half-labelW, listChoices)
	bottom := yr + rowH + extraSaves

	yl := heading(0, x0, y, half)
	put(u.lSaveDir, x0, yl, labelW, rowH)
	put(u.saveDir, x0+labelW, yl, half-labelW-2*btnW-12, rowH)
	put(u.saveDirBrowse, x0+half-2*btnW-6, yl, btnW, rowH)
	put(u.saveRefresh, x0+half-btnW, yl, btnW, rowH)
	yl += rowH + 8
	const below = 8 + rowH + 3 + 20 // the save file and its details
	put(u.list, x0, yl, half, bottom-below-yl)
	if !dry {
		u.sizeColumns(half)
	}
	yl = bottom - below + 8
	put(u.lSave, x0, yl, labelW, rowH)
	put(u.save, x0+labelW, yl, half-labelW-100, rowH)
	put(u.saveChoose, x0+half-94, yl, 94, rowH)
	put(u.saveInfo, x0, yl+rowH+3, half, 20)
	y = bottom + 14

	// 4 Options, in columns
	y = heading(3, x0, y, cw)
	const colGap = 26
	n := len(optionColumns)
	colW := (cw - (n-1)*colGap) / n
	bottom = y
	next := u.options
	for i, col := range optionColumns {
		x, yo := x0+i*(colW+colGap), y
		if !dry {
			put(u.groups[i], x, yo-3, colW, 20)
		}
		yo += 21
		for range col.Options {
			if !dry {
				u.placeOption(next[0], put, x, yo, colW)
				next = next[1:]
			}
			yo += rowH + 4
		}
		bottom = max(bottom, yo)
	}
	y = bottom + 2
	put(u.optHint, x0, y, cw, 34)
	y += 34 + 8

	// 5 Convert: the buttons on the left, the log on the right
	y = heading(4, x0, y, cw)
	const left = 392
	put(u.convert, x0, y, 130, 32)
	put(u.cancel, x0+138, y, 84, 32)
	put(u.status, x0+234, y+4, left-234, 24)
	put(u.progress, x0, y+42, left, 12)
	for i, b := range u.openBtns {
		put(b, x0+i%2*(left/2+3), y+66+i/2*33, left/2-3, 28)
	}
	const logH = 66 + 33 + 28
	put(u.log, x0+left+16, y, cw-left-16, logH+extraLog)
	return y + logH + extraLog + 12
}

// placeOption puts an option on a row of w units.
func (u *gui) placeOption(o *optionBox, put func(h uintptr, x, y, w, hh int), x, y, w int) {
	put(o.label, x, y, labelW, rowH)
	switch bx, bw := x+labelW, w-labelW; o.Key {
	case keyMergeNatives:
		put(o.box, x, y+1, w, 22)
	case keySmallCountries:
		put(o.box, bx, y, 48, rowH)
		put(o.extra, bx+54, y+4, bw-54, 18)
	case keyCK3Save:
		put(o.box, bx, y, bw-74, rowH)
		put(o.extra, x+w-70, y, 70, rowH)
	default:
		put(o.box, bx, y, bw, listChoices)
	}
}

// sizeColumns divides w units over the columns of the save list. A narrow one
// has no room for the EU5 version and the size.
func (u *gui) sizeColumns(w int) {
	widths := []int{0, 78, 130, 78, 62, 112}
	if w < 640 {
		widths[2], widths[3], widths[4] = 110, 0, 0
	}
	rest := w - 4 - 20 // borders and a vertical scroll bar
	for _, cw := range widths {
		rest -= cw
	}
	widths[0] = max(rest, 140)
	for i, cw := range widths {
		sendMessage(u.list, lvmSetColumnWidth, uintptr(i), uintptr(u.s(cw)))
	}
}

// ---------------------------------------------------------------- scrolling

// setScrollBar shows how far the window is scrolled. Windows takes the bar away
// when everything fits.
func (u *gui) setScrollBar() {
	si := scrollInfo{FMask: sifRange | sifPage | sifPos, NMax: int32(u.contentH - 1), NPage: uint32(u.pageH), NPos: int32(u.scroll)}
	si.CbSize = uint32(unsafe.Sizeof(si))
	pSetScrollInfo.Call(u.hwnd, sbVert, uintptr(unsafe.Pointer(&si)), 1)
}

// scrollTo moves the content so that y (in pixels) is at the top.
func (u *gui) scrollTo(y int) {
	y = max(min(y, u.contentH-u.pageH), 0)
	dy := u.scroll - y
	if dy == 0 {
		return
	}
	u.scroll = y
	u.setScrollBar()
	pScrollWindowEx.Call(u.hwnd, 0, uintptr(dy), 0, 0, 0, 0, swScrollChildren|swInvalidate|swErase)
	pUpdateWindow.Call(u.hwnd)
}

func (u *gui) onScrollBar(code int) {
	line, page := u.s(rowH+4), max(u.pageH-u.s(60), u.s(60))
	switch code {
	case sbLineUp:
		u.scrollTo(u.scroll - line)
	case sbLineDown:
		u.scrollTo(u.scroll + line)
	case sbPageUp:
		u.scrollTo(u.scroll - page)
	case sbPageDown:
		u.scrollTo(u.scroll + page)
	case sbThumbTrack, sbThumbPosition:
		si := scrollInfo{FMask: sifTrackPos}
		si.CbSize = uint32(unsafe.Sizeof(si))
		if r, _, _ := pGetScrollInfo.Call(u.hwnd, sbVert, uintptr(unsafe.Pointer(&si))); r != 0 {
			u.scrollTo(int(si.NTrackPos))
		}
	}
}

// wheel scrolls the window by the mouse wheel: three rows a notch (120).
func (u *gui) wheel(wp uintptr) {
	notches := int(int16(hiword(wp)))
	u.scrollTo(u.scroll - mulDiv(notches, 3*u.s(rowH+4), 120))
}

// showFocus scrolls the control with the keyboard focus into sight.
func (u *gui) showFocus() {
	f, _, _ := pGetFocus.Call()
	if f == 0 || f == u.hwnd || u.contentH <= u.pageH {
		return
	}
	var rc rect
	pGetWindowRect.Call(f, uintptr(unsafe.Pointer(&rc)))
	pMapWindowPoints.Call(0, u.hwnd, uintptr(unsafe.Pointer(&rc)), 2)
	gap := u.s(10)
	switch {
	case int(rc.Top) < gap:
		u.scrollTo(u.scroll + int(rc.Top) - gap)
	case int(rc.Bottom) > u.pageH-gap:
		u.scrollTo(u.scroll + min(int(rc.Bottom)-u.pageH+gap, int(rc.Top)-gap))
	}
}
