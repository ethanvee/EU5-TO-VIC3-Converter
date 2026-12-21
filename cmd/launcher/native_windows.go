//go:build windows

package main

// The native launcher window: plain Win32 controls (comctl32 v6 visual styles
// through the manifest in rsrc_windows_amd64.syso), Segoe UI, per-monitor DPI
// aware. Everything runs on the main thread, which init() locked; the
// conversion runs in goroutines (backend.go) and a 300 ms timer copies its
// state into the window.

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const className = "EU5ToVic3LauncherWindow"

// Control IDs.
const (
	idDetect = 100 + iota
	idSaveDir
	idSaveDirBrowse
	idSaveRefresh
	idSaveList
	idSave
	idSaveChoose
	idModName
	idInstall
	idEnableV3
	idV3Mods
	idV3ModsBrowse
	idEU5
	idEU5Browse
	idVic3
	idVic3Browse
	idEU5Mod
	idPop
	idEcon
	idEconSize
	idCult
	idCityN
	idFlags
	idAI
	idMinProv
	idMerge
	idTaboo
	idCK3Save
	idCK3SaveChoose
	idAccepted
	idUnowned
	idRank
	idLegacy
	idCultGoods
	idIndustry
	idWealth
	idHomelands
	idColony
	idArmy
	idUnclothed
	idTaxation
	idSocietal
	idStartTech
	idRuling
	idStrongCrown
	idBureaucracy
	idConvert
	idCancel
	idOpenOut
	idOpenReport
	idOpenInstalled
	idOpenLog
	idLog
)

const (
	timerPersist = 1 // debounced: settings changed
	timerPoll    = 2 // conversion running
	timerDetails = 3 // details of binary saves are being read
)

type fontKind int

const (
	fontNormal fontKind = iota
	fontHeading
	fontTitle
	fontMono
	fontCount
)

// Text colours of labels; colorHint and colorText follow the system colours.
const (
	colorHint = 0xFF000000 + iota
	colorText
)

var (
	colorOK      = rgb(0x10, 0x7C, 0x10)
	colorBad     = rgb(0xC4, 0x2B, 0x1C)
	colorAccent  = rgb(0x00, 0x5A, 0x9E)
	colorPending = rgb(0x9D, 0x5D, 0x00)
)

const otherModValue = "\x00other"

var (
	popModes  = []string{"eu5", "blend", "vanilla"}
	popLabels = []string{
		"eu5 — your EU5 numbers 1 to 1 (default)",
		"blend — between vanilla 1836 and your EU5 numbers",
		"vanilla — vanilla 1836 totals, EU5 culture and religion mix",
	}
	econModes  = []string{"eu5", "vanilla"}
	econLabels = []string{
		"eu5 — buildings from the EU5 buildings and RGOs (recommended)",
		"vanilla — the Victoria 3 1836 buildings",
	}
	sizeModes  = []string{"0.75", "1", "1.25", "1.5", "2"}
	sizeLabels = []string{"x0.75", "x1 — the size worked out from your EU5 save (default)", "x1.25", "x1.5", "x2"}
	cultModes  = []string{"eu5", "vanilla"}
	cultLabels = []string{
		"eu5 — every EU5 culture its own Victoria 3 culture (recommended)",
		"vanilla — matched to the closest Victoria 3 culture",
	}
	cityModes  = []string{"owner", "location", "vanilla"}
	cityLabels = []string{
		"eu5 — EU5 names, in the owner's language (recommended)",
		"eu5 local — EU5 names, in the local language",
		"vanilla — the Victoria 3 city names",
	}
	flagModes  = []string{"eu5", "plain"}
	flagLabels = []string{
		"eu5 — the flag each nation has in EU5 (recommended)",
		"plain — a simple flag in the nation's map colours",
	}
	aiModes  = []string{"auto", "off"}
	aiLabels = []string{
		"trained — the trained economic AI, if its file is found",
		"vanilla — the normal Victoria 3 AI (default)",
	}
	tabooModes  = []string{"group", "eu5", "ck3"}
	tabooLabels = []string{
		"group — taboos of the Victoria 3 religion group (default)",
		"eu5 — from the EU5 religion and its goods rules",
		"ck3 — from the faith tenets in a CK3 save",
	}
	accModes  = []string{"all", "primary", "share", "modifier"}
	accLabels = []string{
		"all — every EU5 accepted culture is primary; tolerated get some acceptance (default)",
		"primary — up to three accepted cultures are primary (V1.24)",
		"share — primary only with 15% of the population",
		"modifier — accepted cultures get acceptance instead",
	}
	rankModes  = []string{"vanilla", "scaled"}
	rankLabels = []string{
		"vanilla — the Victoria 3 rule (V1.24)",
		"scaled — bar raised to the 1836 level, so fewer great powers (default)",
	}
	legacyModes  = []string{"0", "4", "8", "12"}
	legacyLabels = []string{"off (V1.24)", "top 4 EU5 great powers", "top 8, as many as Victoria 3 has in 1836 (default)", "top 12"}
	indModes     = []string{"tier", "level"}
	indLabels    = []string{
		"tier — by how advanced EU5 production was: mills, manufactories, workshops (default)",
		"level — every EU5 building by its level (V1.24)",
	}
	nudeModes  = []string{"on", "off"}
	nudeLabels = []string{
		"on — followers of unclothed EU5 religions (the Adamites) go unclothed (default)",
		"off — everyone dressed, as in Victoria 3",
	}
	techModes  = []string{"off", "vanilla"}
	techLabels = []string{
		"off — technologies from EU5 advances as in V1.24",
		"vanilla — also every settled country gets the basic technologies vanilla starts almost every country with (default)",
	}
	rulingModes  = []string{"off", "estates"}
	rulingLabels = []string{
		"off — Victoria 3 forms the first government",
		"estates — the strongest EU5 estates become the ruling interest groups (nobles: landowners, clergy: devout, burghers: petty bourgeoisie, peasants: rural folk) (default)",
	}
	crownModes  = []string{"off", "on"}
	crownLabels = []string{
		"off — no strong crown modifier",
		"on — EU5 absolute rule or 65%+ crown power (not republics): armed forces weaker, reforms easier, fading over 20 years (default)",
	}
	bureauModes  = []string{"enough", "control"}
	bureauLabels = []string{
		"enough — administrations for the bureaucracy a country uses, and paper mills for them (default)",
		"control — administrations from EU5 control only; big countries can start without taxes",
	}
	socModes  = []string{"off", "weighted"}
	socLabels = []string{
		"off — EU5 societal values as in V1.24, mostly unread",
		"weighted — EU5 values vote by strength; farming, trade, economy, slavery, migration, power, army and colonial laws follow EU5 (default)",
	}
	taxModes  = []string{"off", "eu5"}
	taxLabels = []string{
		"off — tax law from EU5 laws and government, as in V1.24",
		"eu5 — tax law from who paid EU5's taxes, tax level from how much they paid (default)",
	}
	armyModes  = []string{"eu5", "regiments"}
	armyLabels = []string{
		"eu5 — men, EU5 expected army size or manpower; levies become conscripts (default)",
		"regiments — every EU5 regiment counts once (V1.24)",
	}
	colonyModes  = []string{"off", "fading"}
	colonyLabels = []string{
		"off — no boost (V1.24)",
		"fading — recent EU5 colonies take on their rulers' culture and religion faster for 20 years (default)",
	}
	homeModes  = []string{"eu5", "share"}
	homeLabels = []string{
		"eu5 — where the culture lived in EU5; fewer malaria deaths (default)",
		"share — vanilla homelands and 25% of a state (V1.24)",
	}
	wealthModes  = []string{"economic", "tax"}
	wealthLabels = []string{
		"economic — the EU5 economic base, without control (default)",
		"tax — the EU5 tax base, lowered by control (V1.24)",
	}
	cgModes  = []string{"off", "new"}
	cgLabels = []string{
		"off — obsessions of the Victoria 3 culture (V1.24)",
		"new — plus goods the EU5 culture demands a lot (default)",
	}
	unownedModes  = []string{"natives", "neighbours"}
	unownedLabels = []string{
		"natives — tribal nations unless a country holds half the state (default)",
		"neighbours — the nearest country with land in the same state",
	}
)

type gui struct {
	hwnd    uintptr
	hinst   uintptr
	dpi     int
	ready   bool
	fonts   [fontCount]uintptr
	fontOf  map[uintptr]fontKind
	items   map[uintptr][]string // the choices of each drop-down list
	color   map[uintptr]uint32
	edits   map[uintptr]bool
	bgBrush uintptr

	// header
	title, ver, detectBtn uintptr
	// section headings and their rules
	heads, rules [5]uintptr
	// save game
	lSaveDir, saveDir, saveDirBrowse, saveRefresh, list uintptr
	lSave, save, saveChoose, saveInfo                   uintptr
	// output mod
	lModName, modName, modHint, install, enableV3, lV3Mods, sV3Mods, v3mods, v3modsBrowse uintptr
	// game folders
	lEU5, sEU5, eu5, eu5Browse, lVic3, sVic3, vic3, vic3Browse, lEU5Mod, eu5mod uintptr
	// options
	lPop, pop, lEcon, econ, lSize, size, lCult, cult, lCity, city, lFlags, flags, lAI, ai                                                                                                                         uintptr
	lMinProv, minProv, minProvHint, merge, optHint                                                                                                                                                                uintptr
	lTaboo, taboo, lCK3Save, ck3Save, ck3SaveChoose, lAcc, acc, lUnowned, unowned                                                                                                                                 uintptr
	lRank, rank, lLegacy, legacy, lCG, cg, lInd, ind, lWealth, wealth, lHome, home, lColony, colony, lArmy, army, lNude, nude, lTax, tax, lSoc, soc, lTech, tech, lRuling, ruling, lCrown, crown, lBureau, bureau uintptr
	// convert
	convert, cancel, progress, status, log uintptr
	openBtns                               [4]uintptr

	inputs []uintptr

	detected   detected
	saves      []saveInfo
	modValues  []string
	modPrev    int
	nameEdited bool
	updating   int // > 0 while the program fills controls: ignore their notifications
	lastFocus  uintptr
	pending    struct{ saveDir, save, paths bool }
	running    bool
	runLabel   string // "Converting"
	logNext    int
	result     jobState
}

var (
	g          *gui
	wndProcPtr = syscall.NewCallback(wndProc)
)

// runNative shows the launcher window and runs its message loop until it is
// closed. It returns an error, before showing anything, when the window
// cannot be created; main then uses the web page instead.
func runNative() (err error) {
	defer func() {
		r := recover()
		switch {
		case r == nil:
		case g != nil && g.ready:
			// The window was already up: report it, do not open a second UI.
			showError(fmt.Sprintf("The launcher failed: %v", r))
			err = nil
		default:
			if g != nil && g.hwnd != 0 {
				pDestroyWindow.Call(g.hwnd)
			}
			err = fmt.Errorf("native window failed: %v", r)
		}
	}()
	runtime.LockOSThread()
	for _, p := range []*syscall.LazyProc{pRegisterClassExW, pCreateWindowExW, pInitCommonControlsEx, pCreateFontIndirectW} {
		if e := p.Find(); e != nil {
			return e
		}
	}
	// The manifest asks for per-monitor DPI awareness; this covers an exe
	// whose manifest got lost (DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4).
	if pSetProcessDpiAwarenessCtx.Find() == nil {
		pSetProcessDpiAwarenessCtx.Call(^uintptr(3))
	}
	icc := initCommonControlsEx{DwSize: uint32(unsafe.Sizeof(initCommonControlsEx{})),
		DwICC: iccStandardClasses | iccWin95Classes | iccListViewClasses | iccProgressClass}
	pInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
	if hr, _, _ := pCoInitializeEx.Call(0, coinitApartmentThreaded|coinitDisableOle1DDE); !hresultFailed(hr) {
		defer pCoUninitialize.Call()
	}

	u := &gui{fontOf: map[uintptr]fontKind{}, items: map[uintptr][]string{}, color: map[uintptr]uint32{}, edits: map[uintptr]bool{}, dpi: 96}
	u.hinst, _, _ = pGetModuleHandleW.Call(0)
	u.bgBrush, _, _ = pGetSysColorBrush.Call(colorWindow)
	g = u

	cls := utf16z(className)
	cursor, _, _ := pLoadCursorW.Call(0, idcArrow)
	wc := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		Style:         csHRedraw | csVRedraw,
		LpfnWndProc:   wndProcPtr,
		HInstance:     u.hinst,
		HIcon:         u.loadIcon(sysMetric(smCxIcon), sysMetric(smCyIcon)),
		HCursor:       cursor,
		HbrBackground: colorWindow + 1,
		LpszClassName: &cls[0],
		HIconSm:       u.loadIcon(sysMetric(smCxSmIcon), sysMetric(smCySmIcon)),
	}
	if r, _, e := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx: %v", e)
	}
	title := utf16z(appTitle)
	hwnd, _, e := pCreateWindowExW.Call(wsExControlParent, uintptr(unsafe.Pointer(&cls[0])), uintptr(unsafe.Pointer(&title[0])),
		wsOverlappedWindow|wsClipChildren, cwUseDefault, cwUseDefault, 1000, 860, 0, 0, u.hinst, 0)
	runtime.KeepAlive(cls)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx: %v", e)
	}
	u.hwnd = hwnd
	u.dpi = u.windowDpi()
	u.makeFonts()
	u.createControls()
	u.ready = true
	u.placeWindow()
	u.layout()
	pShowWindow.Call(hwnd, swShowNormal)
	pUpdateWindow.Call(hwnd)
	u.loadState()
	pSetFocus.Call(u.convert)

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if m.Message == wmMouseWheel && u.items[m.Hwnd] != nil && sendMessage(m.Hwnd, cbGetDroppedState, 0, 0) == 0 {
			continue // the wheel over a closed option list would change that option unnoticed
		}
		if d, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	for _, f := range u.fonts {
		deleteObject(f)
	}
	return nil
}

func (u *gui) loadIcon(cx, cy int) uintptr {
	// Icon resource 1 from rsrc_windows_amd64.syso.
	h, _, _ := pLoadImageW.Call(u.hinst, 1, imageIcon, uintptr(cx), uintptr(cy), 0)
	return h
}

// ---------------------------------------------------------------- DPI and fonts

func (u *gui) windowDpi() int {
	if pGetDpiForWindow.Find() == nil {
		if r, _, _ := pGetDpiForWindow.Call(u.hwnd); r != 0 {
			return int(r)
		}
	}
	hdc, _, _ := pGetDC.Call(0)
	if hdc != 0 {
		r, _, _ := pGetDeviceCaps.Call(hdc, logPixelsY)
		pReleaseDC.Call(0, hdc)
		if r != 0 {
			return int(r)
		}
	}
	return 96
}

// s scales 96-DPI units to pixels.
func (u *gui) s(v int) int { return mulDiv(v, u.dpi, 96) }

// unscale converts pixels to 96-DPI units.
func (u *gui) unscale(v int) int { return mulDiv(v, 96, u.dpi) }

func (u *gui) messageFont() logFont {
	ncm := nonClientMetrics{CbSize: uint32(unsafe.Sizeof(nonClientMetrics{}))}
	ok := false
	if pSystemParametersInfoForDpi.Find() == nil {
		r, _, _ := pSystemParametersInfoForDpi.Call(spiGetNonClientMetrics, uintptr(ncm.CbSize), uintptr(unsafe.Pointer(&ncm)), 0, uintptr(u.dpi))
		ok = r != 0
	}
	if !ok {
		r, _, _ := pSystemParametersInfoW.Call(spiGetNonClientMetrics, uintptr(ncm.CbSize), uintptr(unsafe.Pointer(&ncm)), 0)
		ok = r != 0
	}
	if ok && ncm.MessageFont.Height != 0 {
		return ncm.MessageFont
	}
	lf := logFont{Height: int32(-mulDiv(9, u.dpi, 72)), Weight: fwNormal, CharSet: defaultCharset, Quality: clearTypeQualty}
	copy(lf.FaceName[:31], utf16z("Segoe UI"))
	return lf
}

func createFont(lf logFont) uintptr {
	h, _, _ := pCreateFontIndirectW.Call(uintptr(unsafe.Pointer(&lf)))
	return h
}

// makeFonts (re)creates the fonts for the current DPI and gives them to the
// controls.
func (u *gui) makeFonts() {
	old := u.fonts
	base := u.messageFont()
	u.fonts[fontNormal] = createFont(base)

	head := base
	head.Weight = fwSemiBold
	head.Height = int32(mulDiv(int(base.Height), 23, 20))
	u.fonts[fontHeading] = createFont(head)

	title := base
	title.Weight = fwSemiBold
	title.Height = int32(-mulDiv(15, u.dpi, 72))
	u.fonts[fontTitle] = createFont(title)

	face := utf16z("Consolas")
	mono, _, _ := pCreateFontW.Call(uintptr(-mulDiv(9, u.dpi, 72)), 0, 0, 0, fwNormal, 0, 0, 0, defaultCharset, 0, 0,
		clearTypeQualty, fixedPitch|ffModern, uintptr(unsafe.Pointer(&face[0])))
	if mono == 0 {
		mono = createFont(base)
	}
	u.fonts[fontMono] = mono

	for h, k := range u.fontOf {
		sendMessage(h, wmSetFont, u.fonts[k], 1)
	}
	for _, f := range old {
		deleteObject(f)
	}
}

// ---------------------------------------------------------------- controls

func (u *gui) child(class, text string, style, exStyle uint32, id int, font fontKind) uintptr {
	c, t := utf16z(class), utf16z(text)
	h, _, _ := pCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(&c[0])), uintptr(unsafe.Pointer(&t[0])),
		uintptr(wsChild|wsVisible|style), 0, 0, 10, 10, u.hwnd, uintptr(id), u.hinst, 0)
	runtime.KeepAlive(c)
	runtime.KeepAlive(t)
	if h == 0 {
		panic("cannot create a " + class + " control")
	}
	u.fontOf[h] = font
	sendMessage(h, wmSetFont, u.fonts[font], 0)
	return h
}

func (u *gui) label(text string) uintptr {
	return u.child("STATIC", text, ssLeft|ssNoPrefix|ssCenterImage|ssEndEllipsis, 0, -1, fontNormal)
}

// hintWrap is a grey hint that may wrap onto a second line.
func (u *gui) hintWrap(text string) uintptr {
	h := u.child("STATIC", text, ssLeft|ssNoPrefix, 0, -1, fontNormal)
	u.color[h] = colorHint
	return h
}

func (u *gui) hint(text string) uintptr {
	h := u.child("STATIC", text, ssLeft|ssNoPrefix|ssEndEllipsis, 0, -1, fontNormal)
	u.color[h] = colorHint
	return h
}

func (u *gui) statusLabel() uintptr {
	return u.child("STATIC", "", ssRight|ssNoPrefix|ssCenterImage|ssEndEllipsis, 0, -1, fontNormal)
}

func (u *gui) edit(id int, cue string, style uint32) uintptr {
	h := u.child("EDIT", "", wsTabStop|esAutoHScroll|style, wsExClientEdge, id, fontNormal)
	u.edits[h] = true
	if cue != "" {
		c := utf16z(cue)
		sendMessagePtr(h, emSetCueBanner, 0, unsafe.Pointer(&c[0]))
	}
	return h
}

func (u *gui) button(id int, text string) uintptr {
	return u.child("BUTTON", text, wsTabStop|bsPushButton, 0, id, fontNormal)
}

func (u *gui) check(id int, text string) uintptr {
	return u.child("BUTTON", text, wsTabStop|bsAutoCheckBox, 0, id, fontNormal)
}

func (u *gui) combo(id int, items []string) uintptr {
	h := u.child("COMBOBOX", "", wsTabStop|wsVScroll|cbsDropDownList, 0, id, fontNormal)
	sendMessage(h, cbSetMinVisible, 20, 0)
	u.items[h] = items
	for _, it := range items {
		t := utf16z(it)
		sendMessagePtr(h, cbAddString, 0, unsafe.Pointer(&t[0]))
	}
	return h
}

func (u *gui) heading(i int, text string) {
	u.heads[i] = u.child("STATIC", text, ssLeft|ssNoPrefix|ssCenterImage, 0, -1, fontHeading)
	u.color[u.heads[i]] = colorAccent
	u.rules[i] = u.child("STATIC", "", ssEtchedHorz, 0, -1, fontNormal)
}

// createControls makes all controls, in tab order.
func (u *gui) createControls() {
	u.title = u.child("STATIC", "EU5 → Victoria 3 Converter", ssLeft|ssNoPrefix|ssCenterImage, 0, -1, fontTitle)
	u.ver = u.hint("V" + version)
	u.detectBtn = u.button(idDetect, "Auto-detect folders")

	u.heading(0, "1   Save game")
	u.lSaveDir = u.label("Save games folder")
	u.saveDir = u.edit(idSaveDir, "EU5 save games folder", 0)
	u.saveDirBrowse = u.button(idSaveDirBrowse, "Browse…")
	u.saveRefresh = u.button(idSaveRefresh, "Refresh")
	u.list = u.child("SysListView32", "", wsTabStop|wsBorder|lvsReport|lvsSingleSel|lvsShowSelAlways|lvsNoSortHeader, 0, idSaveList, fontNormal)
	ex := uintptr(lvsExFullRowSel | lvsExDoubleBuffer | lvsExLabelTip)
	sendMessage(u.list, lvmSetExtStyle, ex, ex)
	if pSetWindowTheme.Find() == nil {
		explorer := utf16z("Explorer")
		pSetWindowTheme.Call(u.list, uintptr(unsafe.Pointer(&explorer[0])), 0)
	}
	for i, c := range []struct {
		name  string
		right bool
	}{{"File", false}, {"Game date", false}, {"Playthrough", false}, {"EU5 version", false}, {"Size", true}, {"Saved", false}} {
		t := utf16z(c.name)
		col := lvColumn{Mask: lvcfFmt | lvcfWidth | lvcfText | lvcfSubItem, Cx: int32(u.s(100)), PszText: &t[0], ISubItem: int32(i)}
		if c.right {
			col.Fmt = lvcfmtRight
		}
		sendMessagePtr(u.list, lvmInsertColumnW, uintptr(i), unsafe.Pointer(&col))
	}
	u.lSave = u.label("Save file")
	u.save = u.edit(idSave, "…or any .eu5 file", 0)
	u.saveChoose = u.button(idSaveChoose, "Choose file…")
	u.saveInfo = u.child("STATIC", "", ssLeft|ssNoPrefix|ssCenterImage|ssEndEllipsis, 0, -1, fontNormal)

	u.heading(1, "2   Output mod")
	u.lModName = u.label("Mod name")
	u.modName = u.edit(idModName, "Name of the Victoria 3 mod", 0)
	u.modHint = u.hint("")
	u.install = u.check(idInstall, "Install the mod into Victoria 3")
	u.enableV3 = u.check(idEnableV3, "Also switch it on in the Victoria 3 launcher (playset)")
	u.lV3Mods = u.label("Victoria 3 mod folder")
	u.sV3Mods = u.statusLabel()
	u.v3mods = u.edit(idV3Mods, "Documents\\Paradox Interactive\\Victoria 3\\mod", 0)
	u.v3modsBrowse = u.button(idV3ModsBrowse, "Browse…")

	u.heading(2, "3   Game folders")
	u.lEU5 = u.label("Europa Universalis V install")
	u.sEU5 = u.statusLabel()
	u.eu5 = u.edit(idEU5, "Steam\\steamapps\\common\\Europa Universalis V", 0)
	u.eu5Browse = u.button(idEU5Browse, "Browse…")
	u.lVic3 = u.label("Victoria 3 install")
	u.sVic3 = u.statusLabel()
	u.vic3 = u.edit(idVic3, "Steam\\steamapps\\common\\Victoria 3", 0)
	u.vic3Browse = u.button(idVic3Browse, "Browse…")
	u.lEU5Mod = u.label("EU5 mod used by the save (names, CK3-converted religions)")
	u.eu5mod = u.combo(idEU5Mod, nil)

	u.heading(3, "4   Options")
	u.lPop = u.label("Population")
	u.pop = u.combo(idPop, popLabels)
	u.lEcon = u.label("Economy")
	u.econ = u.combo(idEcon, econLabels)
	u.lCult = u.label("Cultures")
	u.cult = u.combo(idCult, cultLabels)
	u.lSize = u.label("Economy size")
	u.size = u.combo(idEconSize, sizeLabels)
	u.lCity = u.label("City names")
	u.city = u.combo(idCityN, cityLabels)
	u.lFlags = u.label("Flags")
	u.flags = u.combo(idFlags, flagLabels)
	u.lAI = u.label("AI")
	u.ai = u.combo(idAI, aiLabels)
	u.lAcc = u.label("Accepted cultures")
	u.acc = u.combo(idAccepted, accLabels)
	u.lUnowned = u.label("Tribal land")
	u.unowned = u.combo(idUnowned, unownedLabels)
	u.lTaboo = u.label("Religious taboos")
	u.taboo = u.combo(idTaboo, tabooLabels)
	u.lRank = u.label("Great power bar")
	u.rank = u.combo(idRank, rankLabels)
	u.lLegacy = u.label("Great power legacy")
	u.legacy = u.combo(idLegacy, legacyLabels)
	u.lCG = u.label("Culture obsessions")
	u.cg = u.combo(idCultGoods, cgLabels)
	u.lInd = u.label("Industry")
	u.ind = u.combo(idIndustry, indLabels)
	u.lWealth = u.label("Wealth")
	u.wealth = u.combo(idWealth, wealthLabels)
	u.lHome = u.label("Homelands")
	u.home = u.combo(idHomelands, homeLabels)
	u.lColony = u.label("Colonies")
	u.colony = u.combo(idColony, colonyLabels)
	u.lArmy = u.label("Army size")
	u.army = u.combo(idArmy, armyLabels)
	u.lNude = u.label("Unclothed")
	u.nude = u.combo(idUnclothed, nudeLabels)
	u.lTax = u.label("Taxation")
	u.tax = u.combo(idTaxation, taxLabels)
	u.lSoc = u.label("Societal values")
	u.soc = u.combo(idSocietal, socLabels)
	u.lTech = u.label("Starting tech")
	u.tech = u.combo(idStartTech, techLabels)
	u.lRuling = u.label("Ruling groups")
	u.ruling = u.combo(idRuling, rulingLabels)
	u.lCrown = u.label("Strong crown")
	u.crown = u.combo(idStrongCrown, crownLabels)
	u.lBureau = u.label("Bureaucracy")
	u.bureau = u.combo(idBureaucracy, bureauLabels)
	u.lMinProv = u.label("Merge small countries")
	u.minProv = u.edit(idMinProv, "0", esNumber)
	sendMessage(u.minProv, emSetLimitText, 3, 0)
	u.minProvHint = u.hint("provinces — 0 = off (default)")
	u.lCK3Save = u.label("CK3 save")
	u.ck3Save = u.edit(idCK3Save, "Only for taboos from CK3: the CK3 save the EU5 game came from", 0)
	u.ck3SaveChoose = u.button(idCK3SaveChoose, "Choose…")
	u.merge = u.check(idMerge, "Merge native nations (off by default)")
	u.optHint = u.hintWrap("Countries with fewer Victoria 3 provinces than this (a state has about 60) join their overlord or biggest neighbour. " +
		"Merging native nations makes neighbouring uncolonised states of one culture one nation. " +
		"The economy size multiplies on top of the size worked out from your EU5 save.")

	u.heading(4, "5   Convert")
	u.convert = u.child("BUTTON", "Convert", wsTabStop|bsDefPushButton, 0, idConvert, fontHeading)
	u.cancel = u.button(idCancel, "Cancel")
	enableWindow(u.cancel, false)
	u.progress = u.child("msctls_progress32", "", pbsSmooth, 0, -1, fontNormal)
	sendMessage(u.progress, pbmSetRange32, 0, 100)
	u.status = u.child("STATIC", "Ready", ssLeft|ssNoPrefix|ssCenterImage|ssEndEllipsis, 0, -1, fontNormal)
	u.log = u.child("EDIT", "", wsTabStop|wsVScroll|esMultiline|esReadOnly|esAutoVScroll, wsExClientEdge, idLog, fontMono)
	u.edits[u.log] = true
	sendMessage(u.log, emSetLimitText, 0, 0)
	for i, t := range []string{"Open output folder", "Open mapping report", "Open installed mod", "Open log.txt"} {
		u.openBtns[i] = u.button(idOpenOut+i, t)
		enableWindow(u.openBtns[i], false)
	}

	u.inputs = []uintptr{u.detectBtn, u.saveDir, u.saveDirBrowse, u.saveRefresh, u.list, u.save, u.saveChoose,
		u.modName, u.install, u.enableV3, u.v3mods, u.v3modsBrowse, u.eu5, u.eu5Browse, u.vic3, u.vic3Browse, u.eu5mod,
		u.pop, u.econ, u.cult, u.size, u.city, u.flags, u.ai, u.acc, u.unowned, u.taboo, u.rank, u.legacy, u.cg, u.ind, u.wealth, u.home, u.colony, u.army, u.nude, u.tax, u.soc, u.tech, u.ruling, u.crown, u.bureau, u.minProv, u.ck3Save, u.ck3SaveChoose, u.merge}
}

// ---------------------------------------------------------------- layout

const (
	minClientW = 880
	minListH   = 72
	minLogH    = 84
)

// placeWindow gives the window its first size (about 1000×880 at 100%),
// limited to the work area of its monitor, and centres it there.
func (u *gui) placeWindow() {
	work := u.workArea()
	cw, ch := u.s(1000), u.s(u.arrange(1000, 0, 0, true)+260)
	w, h := u.windowSize(cw, ch)
	ww, wh := int(work.Right-work.Left), int(work.Bottom-work.Top)
	if w > ww {
		w = ww
	}
	if h > wh {
		h = wh
	}
	x := int(work.Left) + (ww-w)/2
	y := int(work.Top) + (wh-h)/2
	moveWindow(u.hwnd, x, y, w, h)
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

func (u *gui) layout() {
	if !u.ready {
		return
	}
	rc := getClientRect(u.hwnd)
	W, H := u.unscale(int(rc.Right)), u.unscale(int(rc.Bottom))
	if W < 400 || H < 200 { // minimised
		return
	}
	extra := H - u.arrange(W, 0, 0, true)
	listH := extra * 45 / 100
	if listH > 260 {
		listH = 260
	}
	if listH < minListH {
		listH = minListH
	}
	logH := extra - listH
	if logH < minLogH {
		logH = minLogH
	}
	u.arrange(W, listH, logH, false)
}

// arrange places the controls for a client area W units wide, with the given
// heights of the save list and the log, and returns the height used. With
// dry it only measures.
func (u *gui) arrange(W, listH, logH int, dry bool) int {
	const (
		m      = 16 // margin
		rowH   = 25 // edits and buttons
		labelH = 20
		btnW   = 92
		colGap = 28
	)
	put := func(h uintptr, x, y, w, hh int) {
		if !dry && h != 0 {
			if w < 0 {
				w = 0
			}
			moveWindow(h, u.s(x), u.s(y), u.s(w), u.s(hh))
			if u.items[h] != nil {
				u.fitDropList(h, u.s(w))
			}
		}
	}
	x0, cw := m, W-2*m
	y := 12
	put(u.title, x0, y, 330, 32)
	put(u.ver, x0+336, y+10, 140, 18)
	put(u.detectBtn, W-m-160, y+3, 160, 28)
	y += 44

	heading := func(i, x, w int) {
		put(u.heads[i], x, y, w, 22)
		put(u.rules[i], x, y+24, w, 2)
	}

	// 1 Save game
	heading(0, x0, cw)
	y += 32
	lw := 124
	put(u.lSaveDir, x0, y, lw, rowH)
	put(u.saveDir, x0+lw, y, cw-lw-2*btnW-12, rowH)
	put(u.saveDirBrowse, W-m-2*btnW-6, y, btnW, rowH)
	put(u.saveRefresh, W-m-btnW, y, btnW, rowH)
	y += rowH + 8
	put(u.list, x0, y, cw, listH)
	if !dry {
		u.sizeColumns(cw)
	}
	y += listH + 8
	put(u.lSave, x0, y, lw, rowH)
	put(u.save, x0+lw, y, cw-lw-116, rowH)
	put(u.saveChoose, W-m-110, y, 110, rowH)
	y += rowH + 4
	put(u.saveInfo, x0, y, cw, labelH)
	y += labelH + 14

	// 2 Output mod and 3 Game folders, side by side
	colW := (cw - colGap) / 2
	xr := x0 + colW + colGap
	statW := 170
	heading(1, x0, colW)
	heading(2, xr, colW)
	y += 32
	yl := y
	put(u.lModName, x0, yl, colW, labelH)
	yl += labelH + 2
	put(u.modName, x0, yl, colW, rowH)
	yl += rowH + 2
	put(u.modHint, x0, yl, colW, 18)
	yl += 24
	put(u.install, x0, yl, colW, 22)
	yl += 24
	put(u.enableV3, x0+20, yl, colW-20, 22)
	yl += 30
	put(u.lV3Mods, x0, yl, colW-statW, labelH)
	put(u.sV3Mods, x0+colW-statW, yl, statW, labelH)
	yl += labelH + 2
	put(u.v3mods, x0, yl, colW-btnW-6, rowH)
	put(u.v3modsBrowse, x0+colW-btnW, yl, btnW, rowH)
	yl += rowH

	yr := y
	for _, r := range [][4]uintptr{{u.lEU5, u.sEU5, u.eu5, u.eu5Browse}, {u.lVic3, u.sVic3, u.vic3, u.vic3Browse}} {
		put(r[0], xr, yr, colW-statW, labelH)
		put(r[1], xr+colW-statW, yr, statW, labelH)
		yr += labelH + 2
		put(r[2], xr, yr, colW-btnW-6, rowH)
		put(r[3], xr+colW-btnW, yr, btnW, rowH)
		yr += rowH + 8
	}
	put(u.lEU5Mod, xr, yr, colW, labelH)
	yr += labelH + 2
	put(u.eu5mod, xr, yr, colW, 320) // a drop-down list's height includes its list
	yr += rowH
	y = max(yl, yr) + 18

	// 4 Options
	heading(3, x0, cw)
	y += 32
	ow := 150
	pair := func(la, ca, lb, cb uintptr) {
		put(la, x0, y, ow, rowH)
		put(ca, x0+ow, y, colW-ow, 320) // a drop-down list's height includes its list
		put(lb, xr, y, ow, rowH)
		put(cb, xr+ow, y, colW-ow, 320)
		y += rowH + 8
	}
	// left: people and cultures, then the rest; right: the economy block,
	// then religion (the CK3 save sits under the taboos that use it)
	pair(u.lPop, u.pop, u.lEcon, u.econ)
	pair(u.lCult, u.cult, u.lSize, u.size)
	pair(u.lHome, u.home, u.lWealth, u.wealth)
	pair(u.lAcc, u.acc, u.lInd, u.ind)
	pair(u.lCG, u.cg, u.lTax, u.tax)
	pair(u.lCity, u.city, u.lTaboo, u.taboo)
	// Flags on the left, the CK3 save on the right: one row, so pair cannot be used
	put(u.lFlags, x0, y, ow, rowH)
	put(u.flags, x0+ow, y, colW-ow, 320)
	put(u.lCK3Save, xr, y, ow, rowH)
	put(u.ck3Save, xr+ow, y, colW-ow-btnW-6, rowH)
	put(u.ck3SaveChoose, xr+colW-btnW, y, btnW, rowH)
	y += rowH + 8
	pair(u.lAI, u.ai, u.lTech, u.tech)
	pair(u.lArmy, u.army, u.lNude, u.nude)
	pair(u.lRank, u.rank, u.lLegacy, u.legacy)
	pair(u.lUnowned, u.unowned, u.lColony, u.colony)
	pair(u.lRuling, u.ruling, u.lCrown, u.crown)
	put(u.lSoc, xr, y, ow, rowH) // beside the small-countries row
	put(u.soc, xr+ow, y, colW-ow, 320)
	put(u.lMinProv, x0, y, ow, rowH)
	put(u.minProv, x0+ow, y, 56, rowH)
	put(u.minProvHint, x0+ow+64, y+4, colW-ow-64, 18)
	y += rowH + 8
	put(u.merge, x0, y+2, colW, 22)
	put(u.lBureau, xr, y, ow, rowH) // beside the native nations box
	put(u.bureau, xr+ow, y, colW-ow, 320)
	y += rowH + 6
	put(u.optHint, x0, y, cw, 34)
	y += 34 + 10

	// 5 Convert
	heading(4, x0, cw)
	y += 32
	put(u.convert, x0, y, 130, 32)
	put(u.cancel, x0+138, y, 96, 32)
	px := x0 + 138 + 96 + 14
	statusW := 230
	put(u.progress, px, y+9, W-m-statusW-12-px, 14)
	put(u.status, W-m-statusW, y+4, statusW, 24)
	y += 32 + 8
	put(u.log, x0, y, cw, logH)
	y += logH + 8
	bw := (cw - 3*8) / 4
	if bw > 180 {
		bw = 180
	}
	for i, b := range u.openBtns {
		put(b, x0+i*(bw+8), y, bw, 28)
	}
	y += 28 + 14
	return y
}

func (u *gui) sizeColumns(cw int) {
	widths := []int{0, 90, 180, 90, 70, 125}
	rest := cw - 4 - 22 // borders and a vertical scroll bar
	for _, w := range widths[1:] {
		rest -= w
	}
	widths[0] = max(rest, 140)
	for i, w := range widths {
		sendMessage(u.list, lvmSetColumnWidth, uintptr(i), uintptr(u.s(w)))
	}
}

// ---------------------------------------------------------------- window procedure

func wndProc(hwnd, m, wp, lp uintptr) (ret uintptr) {
	u := g
	if u == nil || !u.ready || hwnd != u.hwnd {
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		return r
	}
	defer func() {
		if r := recover(); r != nil {
			messageBox(hwnd, fmt.Sprintf("Unexpected error in the launcher: %v", r), appTitle, mbIconError)
			ret = 0
		}
	}()
	switch uint32(m) {
	case wmSize:
		u.layout()
		return 0
	case wmGetMinMaxInfo:
		mmi := (*minMaxInfo)(lparamPtr(lp))
		w, h := u.windowSize(u.s(minClientW), u.s(u.arrange(minClientW, minListH, minLogH, true)))
		mmi.PtMinTrackSize = point{int32(w), int32(h)}
		return 0
	case wmDpiChanged:
		u.dpi = int(hiword(wp))
		if u.dpi == 0 {
			u.dpi = 96
		}
		u.makeFonts()
		rc := (*rect)(lparamPtr(lp))
		moveWindow(hwnd, int(rc.Left), int(rc.Top), int(rc.Right-rc.Left), int(rc.Bottom-rc.Top))
		u.layout()
		return 0
	case wmSettingChange, wmThemeChanged:
		if uint32(m) == wmSettingChange && wp != spiSetNonClientMetrics {
			break
		}
		u.makeFonts()
		u.layout()
	case wmSysColorChange:
		u.bgBrush, _, _ = pGetSysColorBrush.Call(colorWindow)
		pInvalidateRect.Call(hwnd, 0, 1)
	case wmCtlColorStatic, wmCtlColorBtn:
		return u.ctlColor(wp, lp)
	case wmCommand:
		u.command(int(loword(wp)), hiword(wp))
		return 0
	case wmNotify:
		hdr := (*nmHdr)(lparamPtr(lp))
		if hdr.IdFrom == idSaveList && hdr.Code == lvnItemChanged && u.updating == 0 {
			nm := (*nmListView)(lparamPtr(lp))
			if nm.UChanged&lvifState != 0 && nm.UNewState&lvisSelected != 0 && nm.UOldState&lvisSelected == 0 {
				if i := int(nm.IItem); i >= 0 && i < len(u.saves) {
					u.chooseSave(u.saves[i].Path)
				}
			}
		}
		return 0
	case wmTimer:
		switch wp {
		case timerPersist:
			u.flush()
		case timerPoll:
			u.poll()
		case timerDetails:
			u.refreshDetails()
		}
		return 0
	case wmActivate:
		// Keep the keyboard focus on the same control when the window is
		// switched away from and back, like a dialog.
		if loword(wp) == waInactive {
			if f, _, _ := pGetFocus.Call(); f != 0 {
				u.lastFocus = f
			}
		} else if u.lastFocus != 0 {
			pSetFocus.Call(u.lastFocus)
			return 0
		}
	case wmClose:
		if u.running || job.isRunning() {
			if messageBox(hwnd, "A conversion is still running. Stop it and close the launcher?", appTitle, mbYesNo|mbIconWarning) != idYes {
				return 0
			}
			cancelConvert()
		} else {
			u.flush()
		}
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		killTimer(hwnd, timerPersist)
		killTimer(hwnd, timerPoll)
		killTimer(hwnd, timerDetails)
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

// ctlColor gives labels, check boxes and the log the window background and
// their text colour.
func (u *gui) ctlColor(hdc, ctl uintptr) uintptr {
	if u.edits[ctl] && ctl != u.log {
		// Read-only or disabled edit boxes keep the system look.
		r, _, _ := pDefWindowProcW.Call(u.hwnd, wmCtlColorStatic, hdc, ctl)
		return r
	}
	col, ok := u.color[ctl]
	switch {
	case !ok || col == colorText:
		col = sysColor(colorWindowText)
	case col == colorHint:
		col = sysColor(colorGrayText)
	}
	pSetTextColor.Call(hdc, uintptr(col))
	pSetBkColor.Call(hdc, uintptr(sysColor(colorWindow)))
	return u.bgBrush
}

func (u *gui) command(id int, code uint32) {
	if u.updating > 0 {
		return
	}
	switch id {
	case idSaveDir:
		if code == enChange {
			u.pending.saveDir = true
			u.schedule()
		}
	case idSave:
		if code == enChange {
			u.pending.save = true
			u.schedule()
		}
	case idEU5, idVic3, idV3Mods:
		if code == enChange {
			u.pending.paths = true
			u.schedule()
		}
	case idModName:
		if code == enChange {
			u.nameEdited = strings.TrimSpace(getText(u.modName)) != ""
			u.updateModHint()
			u.schedule()
		}
	case idMinProv:
		if code == enChange {
			u.schedule()
		}
	case idEU5Mod:
		if code == cbnSelChange {
			u.onModSelected()
		}
	case idPop, idEconSize, idCult, idCityN, idFlags, idAI, idAccepted, idUnowned, idRank, idLegacy, idCultGoods, idIndustry, idWealth, idHomelands, idColony, idArmy, idUnclothed, idTaxation, idSocietal, idStartTech, idRuling, idStrongCrown, idBureaucracy:
		if code == cbnSelChange {
			u.schedule()
		}
	case idEcon:
		if code == cbnSelChange {
			u.updateEconControls()
			u.schedule()
		}
	case idTaboo:
		if code == cbnSelChange {
			u.updateTabooControls()
			u.schedule()
		}
	case idCK3Save:
		if code == enChange {
			u.schedule()
		}
	}
	if code != bnClicked {
		return
	}
	switch id {
	case idInstall:
		enableWindow(u.enableV3, isChecked(u.install))
		u.schedule()
	case idEnableV3, idMerge:
		u.schedule()
	case idDetect:
		u.onDetect()
	case idSaveDirBrowse:
		u.browseInto(u.saveDir, "EU5 save games folder")
	case idSaveRefresh:
		u.loadSaves()
	case idSaveChoose:
		p, err := pickSaveFile(u.hwnd, getText(u.save), getText(u.saveDir))
		if err != nil {
			u.warn(err.Error())
		} else if p != "" {
			u.chooseSave(p)
		}
	case idV3ModsBrowse:
		u.browseInto(u.v3mods, "Victoria 3 mod folder")
	case idEU5Browse:
		u.browseInto(u.eu5, "Europa Universalis V install folder")
	case idVic3Browse:
		u.browseInto(u.vic3, "Victoria 3 install folder")
	case idCK3SaveChoose:
		p, err := pickFile(u.hwnd, getText(u.ck3Save), u.detected.CK3Saves, "Choose the CK3 save the EU5 game came from", "CK3 save games (*.ck3)", "ck3")
		if err != nil {
			u.warn(err.Error())
		} else if p != "" {
			setText(u.ck3Save, p)
			u.flush()
		}
	case idConvert:
		u.onConvert()
	case idCancel:
		cancelConvert()
		u.setStatus("Cancelling…", colorPending)
	case idOpenOut:
		u.open(u.result.OutDir)
	case idOpenReport:
		u.open(u.result.Report)
	case idOpenInstalled:
		u.open(u.result.Installed)
	case idOpenLog:
		u.open(u.result.LogFile)
	}
}

// ---------------------------------------------------------------- behaviour

func (u *gui) warn(text string) { messageBox(u.hwnd, text, appTitle, mbIconWarning) }

func (u *gui) setLabel(h uintptr, text string, col uint32) {
	u.color[h] = col
	setText(h, text)
	pInvalidateRect.Call(h, 0, 1)
}

func (u *gui) setStatus(text string, col uint32) { u.setLabel(u.status, text, col) }

// fill sets a control's text without reacting to the change.
func (u *gui) fill(h uintptr, text string) {
	u.updating++
	setText(h, text)
	u.updating--
}

func (u *gui) schedule() { setTimer(u.hwnd, timerPersist, 500) }

// flush handles the pending changes now and saves the settings.
func (u *gui) flush() {
	killTimer(u.hwnd, timerPersist)
	p := u.pending
	u.pending.saveDir, u.pending.save, u.pending.paths = false, false, false
	if p.saveDir {
		u.loadSaves()
	}
	if p.save {
		u.onSaveChanged()
	}
	if p.paths {
		u.checkPaths()
	}
	if !u.running {
		storeSettings(clean(u.settings()))
	}
}

func comboIndex(values []string, v string) int {
	for i, x := range values {
		if strings.EqualFold(x, v) {
			return i
		}
	}
	return 0
}

func comboValue(h uintptr, values []string) string {
	i := int(int32(sendMessage(h, cbGetCurSel, 0, 0)))
	if i < 0 || i >= len(values) {
		return values[0]
	}
	return values[i]
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// settings reads the configuration.txt keys from the controls.
func (u *gui) settings() map[string]string {
	n, _ := strconv.Atoi(strings.TrimSpace(getText(u.minProv)))
	mod := ""
	if i := int(int32(sendMessage(u.eu5mod, cbGetCurSel, 0, 0))); i >= 0 && i < len(u.modValues) && u.modValues[i] != otherModValue {
		mod = u.modValues[i]
	}
	return map[string]string{
		"SaveGame":            getText(u.save),
		"OutputName":          getText(u.modName),
		"EU5Directory":        getText(u.eu5),
		"Vic3Directory":       getText(u.vic3),
		"EU5SaveDirectory":    getText(u.saveDir),
		"V3ModDirectory":      getText(u.v3mods),
		"InstallMod":          yesNo(isChecked(u.install)),
		"EnableModInVic3":     yesNo(isChecked(u.enableV3)),
		"EU5ModDirectory":     mod,
		"PopulationMode":      comboValue(u.pop, popModes),
		"Economy":             comboValue(u.econ, econModes),
		"EconomySize":         comboValue(u.size, sizeModes),
		"Cultures":            comboValue(u.cult, cultModes),
		"CityNames":           comboValue(u.city, cityModes),
		"Flags":               comboValue(u.flags, flagModes),
		"TrainedAI":           comboValue(u.ai, aiModes),
		"AcceptedCultures":    comboValue(u.acc, accModes),
		"UnownedLand":         comboValue(u.unowned, unownedModes),
		"RankThresholds":      comboValue(u.rank, rankModes),
		"GreatPowerLegacy":    comboValue(u.legacy, legacyModes),
		"CultureGoods":        comboValue(u.cg, cgModes),
		"IndustryWeight":      comboValue(u.ind, indModes),
		"WealthBase":          comboValue(u.wealth, wealthModes),
		"Homelands":           comboValue(u.home, homeModes),
		"ColonyConversion":    comboValue(u.colony, colonyModes),
		"ArmySize":            comboValue(u.army, armyModes),
		"Taxation":            comboValue(u.tax, taxModes),
		"SocietalValues":      comboValue(u.soc, socModes),
		"StartingTech":        comboValue(u.tech, techModes),
		"RulingGroups":        comboValue(u.ruling, rulingModes),
		"StrongCrown":         comboValue(u.crown, crownModes),
		"Bureaucracy":         comboValue(u.bureau, bureauModes),
		"UnclothedPortraits":  comboValue(u.nude, nudeModes),
		"MinCountryProvinces": strconv.Itoa(n),
		"MergeNativeNations":  yesNo(isChecked(u.merge)),
		"TabooSource":         comboValue(u.taboo, tabooModes),
		"CK3SaveGame":         getText(u.ck3Save),
	}
}

// loadState fills the window from configuration.txt and the detected folders.
func (u *gui) loadState() {
	s, d := initialSettings()
	u.detected = d
	u.updating++
	setText(u.save, s["SaveGame"])
	setText(u.modName, s["OutputName"])
	setText(u.eu5, s["EU5Directory"])
	setText(u.vic3, s["Vic3Directory"])
	setText(u.saveDir, s["EU5SaveDirectory"])
	setText(u.v3mods, s["V3ModDirectory"])
	setChecked(u.install, !strings.EqualFold(s["InstallMod"], "no"))
	setChecked(u.enableV3, !strings.EqualFold(s["EnableModInVic3"], "no"))
	enableWindow(u.enableV3, isChecked(u.install))
	setChecked(u.merge, strings.EqualFold(s["MergeNativeNations"], "yes"))
	sendMessage(u.pop, cbSetCurSel, uintptr(comboIndex(popModes, s["PopulationMode"])), 0)
	if n, err := strconv.Atoi(strings.TrimSpace(s["GreatPowerLegacy"])); err == nil && n > 0 && comboIndex(legacyModes, strconv.Itoa(n)) == 0 {
		// a number set in configuration.txt that the list does not have
		legacyModes = append(legacyModes, strconv.Itoa(n))
		t := utf16z(fmt.Sprintf("top %d", n))
		sendMessagePtr(u.legacy, cbAddString, 0, unsafe.Pointer(&t[0]))
	}
	for _, c := range []struct {
		h      uintptr
		values []string
		key    string
	}{{u.econ, econModes, "Economy"}, {u.size, sizeModes, "EconomySize"}, {u.cult, cultModes, "Cultures"}, {u.city, cityModes, "CityNames"},
		{u.flags, flagModes, "Flags"}, {u.ai, aiModes, "TrainedAI"}, {u.acc, accModes, "AcceptedCultures"}, {u.unowned, unownedModes, "UnownedLand"},
		{u.rank, rankModes, "RankThresholds"}, {u.legacy, legacyModes, "GreatPowerLegacy"}, {u.cg, cgModes, "CultureGoods"}, {u.ind, indModes, "IndustryWeight"}, {u.wealth, wealthModes, "WealthBase"}, {u.home, homeModes, "Homelands"}, {u.colony, colonyModes, "ColonyConversion"}, {u.army, armyModes, "ArmySize"}, {u.nude, nudeModes, "UnclothedPortraits"}, {u.tax, taxModes, "Taxation"}, {u.soc, socModes, "SocietalValues"}, {u.tech, techModes, "StartingTech"}, {u.ruling, rulingModes, "RulingGroups"}, {u.crown, crownModes, "StrongCrown"}, {u.bureau, bureauModes, "Bureaucracy"}} {
		sendMessage(c.h, cbSetCurSel, uintptr(comboIndex(c.values, s[c.key])), 0)
	}
	sendMessage(u.taboo, cbSetCurSel, uintptr(comboIndex(tabooModes, s["TabooSource"])), 0)
	setText(u.ck3Save, s["CK3SaveGame"])
	n, _ := strconv.Atoi(s["MinCountryProvinces"])
	setText(u.minProv, strconv.Itoa(max(n, 0)))
	u.updating--
	u.nameEdited = strings.TrimSpace(s["OutputName"]) != ""
	u.updateTabooControls()
	u.updateEconControls()
	u.loadEU5Mods(s["EU5ModDirectory"])
	u.checkPaths()
	u.loadSaves()
	u.showSave()
	u.updateModHint()
	if !exists(convExe) {
		u.setStatus("EU5ToVic3.exe not found", colorBad)
		u.appendLog([]string{"EU5ToVic3.exe was not found next to the launcher (" + convDir + ")."})
	}
}

func (u *gui) checkPaths() {
	pc := checkPaths(getText(u.eu5), getText(u.vic3), getText(u.v3mods))
	badge := func(h uintptr, ok bool, okText, badText string) {
		if ok {
			u.setLabel(h, okText, colorOK)
		} else {
			u.setLabel(h, badText, colorBad)
		}
	}
	badge(u.sEU5, pc.EU5, "found", "not an EU5 install")
	badge(u.sVic3, pc.Vic3, "found", "not a Victoria 3 install")
	if pc.V3Mods && !pc.V3ModsExists {
		u.setLabel(u.sV3Mods, "will be created", colorPending)
	} else {
		badge(u.sV3Mods, pc.V3Mods, "found", "Victoria 3 user folder not found")
	}
}

func (u *gui) listItem(i int, cols []string) {
	t := utf16z(cols[0])
	it := lvItem{Mask: lvifText | lvifParam, IItem: int32(i), PszText: &t[0], LParam: uintptr(i)}
	idx := sendMessagePtr(u.list, lvmInsertItemW, 0, unsafe.Pointer(&it))
	for k := 1; k < len(cols); k++ {
		s := utf16z(cols[k])
		sub := lvItem{ISubItem: int32(k), PszText: &s[0]}
		sendMessagePtr(u.list, lvmSetItemTextW, idx, unsafe.Pointer(&sub))
	}
}

// loadSaves fills the save list from the save games folder.
func (u *gui) loadSaves() {
	u.updating++
	defer func() { u.updating-- }()
	sendMessage(u.list, lvmDeleteAllItems, 0, 0)
	u.saves = nil
	dir := strings.TrimSpace(getText(u.saveDir))
	if dir == "" {
		u.listItem(0, []string{"Set the EU5 save games folder."})
		return
	}
	saves, ok := listSaves(dir)
	switch {
	case !ok:
		u.listItem(0, []string{"Folder not found."})
		return
	case len(saves) == 0:
		u.listItem(0, []string{"No .eu5 saves in this folder."})
		return
	}
	for i, s := range saves {
		date := s.Date
		if date == "" {
			date = s.Kind
		}
		u.listItem(i, []string{s.File, date, s.Name, s.Version, fmt.Sprintf("%.0f MB", s.SizeMB), s.Modified})
	}
	u.saves = saves
	u.selectSaveRow()
	for _, s := range saves {
		if s.Pending {
			setTimer(u.hwnd, timerDetails, 2000)
			break
		}
	}
}

// refreshDetails reloads the save list once the background reader has read
// the details of binary saves (timer, every 2 s while any are pending).
func (u *gui) refreshDetails() {
	killTimer(u.hwnd, timerDetails)
	if u.running {
		setTimer(u.hwnd, timerDetails, 2000)
		return
	}
	pending := false
	for _, s := range u.saves {
		if !s.Pending {
			continue
		}
		pending = true
		if !readSaveInfo(s.Path).Pending {
			u.loadSaves()
			if si, ok := u.showSave(); ok && !u.nameEdited {
				u.fill(u.modName, suggestModName(si))
				u.updateModHint()
			}
			return
		}
	}
	if pending {
		setTimer(u.hwnd, timerDetails, 2000)
	}
}

// selectSaveRow highlights the chosen save in the list.
func (u *gui) selectSaveRow() {
	u.updating++
	defer func() { u.updating-- }()
	clear := lvItem{StateMask: lvisSelected | lvisFocused}
	sendMessagePtr(u.list, lvmSetItemState, ^uintptr(0), unsafe.Pointer(&clear))
	p := getText(u.save)
	for i, s := range u.saves {
		if strings.EqualFold(s.Path, p) {
			sel := lvItem{State: lvisSelected | lvisFocused, StateMask: lvisSelected | lvisFocused}
			sendMessagePtr(u.list, lvmSetItemState, uintptr(i), unsafe.Pointer(&sel))
			sendMessage(u.list, lvmEnsureVisible, uintptr(i), 0)
			return
		}
	}
}

// chooseSave makes p the save game (list click or file dialog).
func (u *gui) chooseSave(p string) {
	u.fill(u.save, p)
	u.onSaveChanged()
	u.schedule()
}

// showSave shows the chosen save's details and returns them.
func (u *gui) showSave() (saveInfo, bool) {
	u.selectSaveRow()
	p := strings.TrimSpace(getText(u.save))
	if p == "" {
		u.setLabel(u.saveInfo, "No save game chosen yet: click one in the list or choose a file.", colorHint)
		return saveInfo{}, false
	}
	s := readSaveInfo(p)
	if s.Modified == "" {
		u.setLabel(u.saveInfo, saveSummary(s), colorBad)
		return s, false
	}
	u.setLabel(u.saveInfo, saveSummary(s), colorText)
	return s, true
}

// onSaveChanged updates the details and, unless the user typed a mod name,
// proposes one from the save.
func (u *gui) onSaveChanged() {
	s, ok := u.showSave()
	if ok && !u.nameEdited {
		u.fill(u.modName, suggestModName(s))
	}
	u.updateModHint()
}

func (u *gui) updateModHint() { setText(u.modHint, modNameHint(getText(u.modName))) }

// loadEU5Mods fills the EU5 mod list and selects current.
func (u *gui) loadEU5Mods(current string) {
	u.updating++
	defer func() { u.updating-- }()
	mods := listEU5Mods(u.detected.EU5Mods)
	auto := "Automatic (your EU5 playset, or the newest CK3 converter mod)"
	for _, m := range mods {
		if m.Num >= 0 {
			auto = "Automatic (your EU5 playset, or the newest CK3 converter mod: " + m.Name + ")"
			break
		}
	}
	values := []string{"", "none"}
	labels := []string{auto, "None (vanilla EU5 save)"}
	for _, m := range mods {
		values = append(values, m.Path)
		labels = append(labels, m.Name)
	}
	sel := -1
	for i, v := range values {
		if strings.EqualFold(v, current) {
			sel = i
			break
		}
	}
	if sel < 0 {
		values = append(values, current)
		labels = append(labels, current)
		sel = len(values) - 1
	}
	values = append(values, otherModValue)
	labels = append(labels, "Other folder…")
	sendMessage(u.eu5mod, cbResetContent, 0, 0)
	for _, l := range labels {
		t := utf16z(l)
		sendMessagePtr(u.eu5mod, cbAddString, 0, unsafe.Pointer(&t[0]))
	}
	u.modValues = values
	sendMessage(u.eu5mod, cbSetCurSel, uintptr(sel), 0)
	u.modPrev = sel
}

func (u *gui) onModSelected() {
	i := int(int32(sendMessage(u.eu5mod, cbGetCurSel, 0, 0)))
	if i < 0 || i >= len(u.modValues) {
		return
	}
	if u.modValues[i] != otherModValue {
		u.modPrev = i
		u.schedule()
		return
	}
	p, err := pickFolder(u.hwnd, u.detected.EU5Mods, "EU5 mod folder used by the save")
	if err != nil {
		u.warn(err.Error())
	}
	if p == "" {
		u.updating++
		sendMessage(u.eu5mod, cbSetCurSel, uintptr(u.modPrev), 0)
		u.updating--
		return
	}
	u.loadEU5Mods(p)
	u.schedule()
}

// browseInto asks for a folder and puts it into the edit box h.
func (u *gui) browseInto(h uintptr, title string) {
	p, err := pickFolder(u.hwnd, getText(h), title)
	if err != nil {
		u.warn("Cannot show the folder dialog: " + err.Error())
		return
	}
	if p == "" {
		return
	}
	setText(h, p) // EN_CHANGE marks what to update
	u.flush()
}

func (u *gui) onDetect() {
	d := detect()
	u.detected = d
	var found []string
	if d.EU5 != "" {
		setText(u.eu5, d.EU5)
		found = append(found, "EU5")
	}
	if d.Vic3 != "" {
		setText(u.vic3, d.Vic3)
		found = append(found, "Victoria 3")
	}
	setText(u.saveDir, d.EU5Saves)
	setText(u.v3mods, d.V3Mods)
	cur := ""
	if i := int(int32(sendMessage(u.eu5mod, cbGetCurSel, 0, 0))); i >= 0 && i < len(u.modValues) && u.modValues[i] != otherModValue {
		cur = u.modValues[i]
	}
	u.loadEU5Mods(cur)
	u.pending.saveDir, u.pending.paths = true, true
	u.flush()
	if len(found) > 0 {
		messageBox(u.hwnd, "Found "+strings.Join(found, " and ")+".\nDocuments: "+d.Documents, appTitle, mbIconInformation)
	} else {
		u.warn("No Steam install found; set the folders by hand.")
	}
}

func (u *gui) open(p string) {
	if !exists(p) {
		u.warn("Not found: " + p)
		return
	}
	if err := openPath(p); err != nil {
		u.warn(err.Error())
	}
}

// ---------------------------------------------------------------- conversion

// updateTabooControls enables the CK3 save only when taboos come from it.
func (u *gui) updateTabooControls() {
	on := comboValue(u.taboo, tabooModes) == "ck3" && !u.running
	enableWindow(u.lCK3Save, on)
	enableWindow(u.ck3Save, on)
	enableWindow(u.ck3SaveChoose, on)
}

func (u *gui) onConvert() {
	if strings.TrimSpace(getText(u.save)) == "" {
		u.warn("Choose a save game first.")
		return
	}
	u.flush()
	if err := startConvert(u.settings()); err != nil {
		u.warn(err.Error())
		return
	}
	u.startPolling("Converting")
}

func (u *gui) startPolling(label string) {
	u.runLabel = label
	setText(u.log, "")
	u.logNext = 0
	u.result = jobState{}
	sendMessage(u.progress, pbmSetState, pbstNormal, 0)
	sendMessage(u.progress, pbmSetPos, 0, 0)
	for _, b := range u.openBtns {
		enableWindow(b, false)
	}
	u.setRunning(true)
	u.setStatus(u.runLabel+"…", colorText)
	setTimer(u.hwnd, timerPoll, 300)
}

func (u *gui) setRunning(on bool) {
	u.running = on
	for _, h := range u.inputs {
		enableWindow(h, !on)
	}
	enableWindow(u.convert, !on)
	enableWindow(u.cancel, on)
	if !on {
		u.updateTabooControls()
		u.updateEconControls()
		enableWindow(u.enableV3, isChecked(u.install))
	}
	if on {
		pSetFocus.Call(u.cancel)
	} else {
		pSetFocus.Call(u.convert)
	}
}

func (u *gui) appendLog(lines []string) {
	if len(lines) == 0 {
		return
	}
	text := strings.Join(lines, "\r\n") + "\r\n"
	n, _, _ := pGetWindowTextLengthW.Call(u.log)
	sendMessage(u.log, emSetSel, n, n)
	t := utf16z(text)
	sendMessagePtr(u.log, emReplaceSel, 0, unsafe.Pointer(&t[0]))
	sendMessage(u.log, emScrollCaret, 0, 0)
}

// poll copies the conversion state into the window (timer, every 300 ms).
func (u *gui) poll() {
	st := job.snapshot(u.logNext)
	if st.Next < u.logNext { // a new run started elsewhere
		setText(u.log, "")
		u.logNext = 0
		return
	}
	u.appendLog(st.Lines)
	u.logNext = st.Next
	u.result = st
	sendMessage(u.progress, pbmSetPos, uintptr(st.Progress), 0)
	if st.Running {
		if !st.Cancelled {
			u.setStatus(fmt.Sprintf("%s… %d%%", u.runLabel, st.Progress), colorText)
		}
		return
	}
	killTimer(u.hwnd, timerPoll)
	u.setRunning(false)
	switch {
	case st.ExitCode == 0:
		u.setStatus("Finished", colorOK)
	case st.Cancelled:
		sendMessage(u.progress, pbmSetState, pbstError, 0)
		u.setStatus("Cancelled", colorBad)
	default:
		sendMessage(u.progress, pbmSetState, pbstError, 0)
		u.setStatus("Failed — see the log", colorBad)
	}
	for i, p := range []string{st.OutDir, st.Report, st.Installed, st.LogFile} {
		enableWindow(u.openBtns[i], p != "")
	}
}

// fitDropList makes the opened list of a drop-down as wide as its longest
// choice, so that a choice and its "(default)" or "(recommended)" can be read
// in full; the closed box keeps its width w.
func (u *gui) fitDropList(h uintptr, w int) {
	hdc, _, _ := pGetDC.Call(h)
	if hdc == 0 {
		return
	}
	old, _, _ := pSelectObject.Call(hdc, u.fonts[u.fontOf[h]])
	need := w
	for _, it := range u.items[h] {
		t := utf16z(it)
		var sz struct{ cx, cy int32 }
		if r, _, _ := pGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(&t[0])), uintptr(len(t)-1), uintptr(unsafe.Pointer(&sz))); r != 0 {
			need = max(need, int(sz.cx)+u.s(16))
		}
	}
	pSelectObject.Call(hdc, old)
	pReleaseDC.Call(h, hdc)
	sendMessage(h, cbSetDroppedWidth, uintptr(need), 0)
}

// updateEconControls enables the economy size, wealth and industry options
// only with Economy = eu5: they size and spread the buildings made from EU5,
// and the vanilla 1836 buildings use none of them.
func (u *gui) updateEconControls() {
	on := comboValue(u.econ, econModes) == "eu5" && !u.running
	for _, h := range []uintptr{u.lSize, u.size, u.lWealth, u.wealth, u.lInd, u.ind} {
		enableWindow(h, on)
	}
}
