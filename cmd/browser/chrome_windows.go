//go:build windows

package main

import (
	"errors"
	"math"
	"time"
	"unsafe"
)

const (
	idBack = iota + 1
	idForward
	idRefresh
	idCacheBust
	idGo
	idURL
)

// Menu command identifiers, kept apart from the control identifiers.
const (
	idMenuExit = 101 + iota
	idMenuUpdates
	idMenuIssue
	idMenuWiki
)

const (
	toolbarHeight  = 52
	buttonWidth    = 38
	buttonHeight   = 28
	sizeHeight     = 14
	goWidth        = 64
	columnWidth    = 112
	statusWidth    = 170
	margin         = 6
	minURLWidth    = 100
	spinnerTimer   = 1
	spinnerTick    = 80 * time.Millisecond
	spinnerTimeout = 15 * time.Second
	spinnerSlices  = 6
	spinnerStep    = 30
)

// chromeActions are the callbacks the native toolbar invokes on the UI thread.
type chromeActions struct {
	back      func()
	forward   func()
	reload    func()
	cacheBust func()
	navigate  func(rawURL string)
	openURL   func(rawURL string)
}

// chrome is the native top-level window with its toolbar controls.
type chrome struct {
	actions chromeActions

	window  uintptr
	content uintptr
	buttons map[int]uintptr
	urlBox  uintptr
	size    uintptr
	status  uintptr

	font       uintptr
	symbolFont uintptr
	smallFont  uintptr
	barBrush   uintptr
	editBrush  uintptr
	urlFrame   rect
	urlStale   bool
	loading    bool
	loadedFrom time.Time
	angle      int
	currentURL string
}

// activeChrome is the single chrome instance; Win32 callbacks cannot carry Go state.
var activeChrome *chrome

var buttonLabels = map[int]string{idBack: "\u2190", idForward: "\u2192", idRefresh: "\u21bb", idCacheBust: "\u21bb", idGo: "GO"}

var buttonColors = map[int]uintptr{
	idRefresh:   rgb(31, 122, 58),
	idCacheBust: rgb(165, 42, 42),
}

var (
	colorFace   = rgb(58, 58, 62)
	colorLight  = rgb(118, 118, 124)
	colorShadow = rgb(18, 18, 20)
	colorText   = rgb(232, 232, 232)
	colorEdit   = rgb(24, 24, 26)
)

var ballColors = [spinnerSlices]uintptr{
	rgb(220, 40, 40), rgb(240, 140, 30), rgb(240, 220, 50),
	rgb(60, 180, 75), rgb(50, 110, 230), rgb(150, 70, 200),
}

// newChrome creates the main window, toolbar controls and the content host.
func newChrome(actions chromeActions) (*chrome, error) {
	instance, _, _ := procGetModuleHandle.Call(0)
	cursor, _, _ := procLoadCursor.Call(0, idcArrow)
	className := utf16Pointer("GoobsBrowserChrome")
	class := wndClassEx{
		windowProc: windowProcedureCallback,
		instance:   instance,
		cursor:     cursor,
		className:  className,
	}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, _ := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return nil, errors.New("register window class failed")
	}

	chromeState := &chrome{actions: actions, buttons: make(map[int]uintptr, 5)}
	chromeState.barBrush, _, _ = procCreateSolidBrush.Call(colorFace)
	chromeState.editBrush, _, _ = procCreateSolidBrush.Call(colorEdit)
	chromeState.font = createFont(-16, "Segoe UI")
	chromeState.symbolFont = createFont(-18, "Segoe UI Symbol")
	chromeState.smallFont = createFont(-11, "Segoe UI")

	window, _, _ := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Pointer("Goobs Browser"))),
		wsOverlappedWindow|wsClipChildren,
		cwUseDefault, cwUseDefault, 1280, 820,
		0, 0, instance, 0,
	)
	if window == 0 {
		return nil, errors.New("create main window failed")
	}
	chromeState.window = window
	activeChrome = chromeState

	darkMode := int32(1)
	procDwmSetWindowAttrib.Call(window, dwmaDarkMode, uintptr(unsafe.Pointer(&darkMode)), unsafe.Sizeof(darkMode))

	chromeState.createMenu()
	chromeState.createControls()
	if chromeState.content == 0 || chromeState.urlBox == 0 {
		return nil, errors.New("create controls failed")
	}
	chromeState.layout()

	return chromeState, nil
}

func (c *chrome) createControls() {
	for _, identifier := range []int{idBack, idForward, idRefresh, idCacheBust, idGo} {
		c.buttons[identifier] = createControl("BUTTON", buttonLabels[identifier], bsOwnerDraw|wsTabStop, c.window, uintptr(identifier))
	}
	c.urlBox = createControl("EDIT", "", esAutoHScroll|wsTabStop, c.window, idURL)
	c.size = createControl("STATIC", "", ssCenter, c.window, 0)
	c.status = createControl("STATIC", "", ssCenterImage|ssEndEllipsis, c.window, 0)
	c.content = createControl("STATIC", "", wsClipSiblings|wsClipChildren, c.window, 0)

	for _, control := range []uintptr{c.urlBox, c.status} {
		procSendMessage.Call(control, wmSetFont, c.font, 1)
	}
	procSendMessage.Call(c.size, wmSetFont, c.smallFont, 1)
	procSendMessage.Call(c.urlBox, emSetMargins, ecLeftRightMargin, 4|4<<16)
	procSetWindowSubclass.Call(c.urlBox, editSubclassCallback, 1, 0)
}

// contentHandle returns the window that hosts the WebView.
func (c *chrome) contentHandle() uintptr { return c.content }

// show makes the main window visible.
func (c *chrome) show() { procShowWindow.Call(c.window, swShow) }

// layout positions every control for the current client size.
func (c *chrome) layout() {
	var client rect
	procGetClientRect.Call(c.window, uintptr(unsafe.Pointer(&client)))
	width, height := client.right, client.bottom

	positionX := int32(margin)
	for _, identifier := range []int{idBack, idForward, idRefresh, idCacheBust} {
		moveWindow(c.buttons[identifier], positionX, 4, buttonWidth, buttonHeight)
		positionX += buttonWidth + 4
	}

	urlWidth := width - positionX - columnWidth - statusWidth - margin*3
	if urlWidth < minURLWidth {
		urlWidth = minURLWidth
	}
	c.urlFrame = rect{positionX, 4, positionX + urlWidth, 4 + buttonHeight}
	moveWindow(c.urlBox, positionX+3, 9, urlWidth-6, 20)
	positionX += urlWidth + margin

	moveWindow(c.buttons[idGo], positionX+(columnWidth-goWidth)/2, 4, goWidth, buttonHeight)
	moveWindow(c.size, positionX, 4+buttonHeight+2, columnWidth, sizeHeight)
	positionX += columnWidth + margin
	moveWindow(c.status, positionX, 4, statusWidth, buttonHeight)

	moveWindow(c.content, 0, toolbarHeight, width, height-toolbarHeight)
	invalidate(c.window, true)
}

// setLoading starts or stops the beach-ball spinner on the GO button.
func (c *chrome) setLoading(loading bool) {
	if c.loading == loading {
		return
	}
	c.loading = loading
	if loading {
		c.loadedFrom = time.Now()
		procSetTimer.Call(c.window, spinnerTimer, uintptr(spinnerTick.Milliseconds()), 0)
	} else {
		procKillTimer.Call(c.window, spinnerTimer)
	}
	invalidate(c.buttons[idGo], false)
}

// setURL shows the page URL unless the user is typing in the box.
func (c *chrome) setURL(address string) {
	c.currentURL = address
	if focus, _, _ := procGetFocus.Call(); focus == c.urlBox {
		c.urlStale = true
		return
	}
	c.urlStale = false
	setWindowText(c.urlBox, address)
}

func (c *chrome) setPageSize(text string) { setWindowText(c.size, text) }
func (c *chrome) setStatus(text string)   { setWindowText(c.status, text) }
func (c *chrome) setTitle(text string)    { setWindowText(c.window, text) }

// applyReport shows the state the page reported. The URL comes from the
// document location through the token-gated channel, not from page markup.
func (c *chrome) applyReport(report pageReport) {
	c.setURL(report.URL)
	c.setLoading(report.Loading)
	c.setPageSize(pageSizeLabel(report.PageBytes))
	c.setTitle(windowTitle(report.URL))
	if !report.Loading {
		c.setStatus("")
	}
}

// handleCommand acts only on clicks that come from our own controls; a zero
// notification code is also used by menus and accelerators.
func (c *chrome) handleCommand(wparam, lparam uintptr) {
	identifier := int(wparam & 0xFFFF)
	notification := wparam >> 16
	if lparam == 0 && notification == 0 {
		c.handleMenu(identifier)
		return
	}
	if identifier == idURL && notification == enKillFocus && c.urlStale {
		c.urlStale = false
		setWindowText(c.urlBox, c.currentURL)
		return
	}
	button, isButton := c.buttons[identifier]
	if !isButton || notification != bnClicked || lparam != button {
		return
	}

	switch identifier {
	case idBack:
		c.actions.back()
	case idForward:
		c.actions.forward()
	case idRefresh:
		c.actions.reload()
	case idCacheBust:
		c.actions.cacheBust()
	case idGo:
		c.actions.navigate(windowText(c.urlBox))
	}
}

func (c *chrome) handleTimer() {
	c.angle = (c.angle + spinnerStep) % 360
	if time.Since(c.loadedFrom) > spinnerTimeout {
		c.setLoading(false)
		return
	}
	invalidate(c.buttons[idGo], false)
}

func (c *chrome) paintBackground(deviceCtx uintptr) {
	var client rect
	procGetClientRect.Call(c.window, uintptr(unsafe.Pointer(&client)))
	fillRect(deviceCtx, client, c.barBrush)
	drawBevel(deviceCtx, c.urlFrame, false)
}

func (c *chrome) drawButton(item *drawItemStruct) {
	identifier := int(item.controlID)
	face, found := buttonColors[identifier]
	if !found {
		face = colorFace
	}
	pressed := item.itemState&odsSelected != 0

	brush, _, _ := procCreateSolidBrush.Call(face)
	defer procDeleteObject.Call(brush)
	fillRect(item.deviceCtx, item.bounds, brush)
	drawBevel(item.deviceCtx, item.bounds, !pressed)

	if identifier == idGo && c.loading {
		c.drawBall(item.deviceCtx, item.bounds)
		return
	}

	area := item.bounds
	if pressed {
		area.left++
		area.top++
	}
	buttonFont := c.font
	if identifier != idGo {
		buttonFont = c.symbolFont
	}
	oldFont, _, _ := procSelectObject.Call(item.deviceCtx, buttonFont)
	procSetBkMode.Call(item.deviceCtx, transparentMode)
	procSetTextColor.Call(item.deviceCtx, colorText)
	label := utf16Pointer(buttonLabels[identifier])
	procDrawText.Call(item.deviceCtx, uintptr(unsafe.Pointer(label)), ^uintptr(0), uintptr(unsafe.Pointer(&area)), dtCenterFlags)
	procSelectObject.Call(item.deviceCtx, oldFont)

	if item.itemState&odsFocus != 0 {
		inner := rect{item.bounds.left + 3, item.bounds.top + 3, item.bounds.right - 3, item.bounds.bottom - 3}
		procDrawFocusRect.Call(item.deviceCtx, uintptr(unsafe.Pointer(&inner)))
	}
}

// drawBall paints a rotating six-color beach ball centered in bounds.
func (c *chrome) drawBall(deviceCtx uintptr, bounds rect) {
	radius := float64(bounds.bottom-bounds.top)/2 - 4
	centerX := float64(bounds.left+bounds.right) / 2
	centerY := float64(bounds.top+bounds.bottom) / 2

	nullPen, _, _ := procGetStockObject.Call(nullPen)
	oldPen, _, _ := procSelectObject.Call(deviceCtx, nullPen)
	for slice := 0; slice < spinnerSlices; slice++ {
		start := float64(c.angle+slice*360/spinnerSlices) * math.Pi / 180
		end := start + 2*math.Pi/spinnerSlices
		brush, _, _ := procCreateSolidBrush.Call(ballColors[slice])
		oldBrush, _, _ := procSelectObject.Call(deviceCtx, brush)
		procPie.Call(deviceCtx,
			uintptr(int32(centerX-radius)), uintptr(int32(centerY-radius)),
			uintptr(int32(centerX+radius)), uintptr(int32(centerY+radius)),
			uintptr(int32(centerX+radius*math.Cos(start))), uintptr(int32(centerY-radius*math.Sin(start))),
			uintptr(int32(centerX+radius*math.Cos(end))), uintptr(int32(centerY-radius*math.Sin(end))),
		)
		procSelectObject.Call(deviceCtx, oldBrush)
		procDeleteObject.Call(brush)
	}
	procSelectObject.Call(deviceCtx, oldPen)
}

// drawBevel draws a Windows 98 style raised or sunken edge.
func drawBevel(deviceCtx uintptr, bounds rect, raised bool) {
	topLeft, bottomRight := colorLight, colorShadow
	if !raised {
		topLeft, bottomRight = colorShadow, colorLight
	}
	light, _, _ := procCreateSolidBrush.Call(topLeft)
	dark, _, _ := procCreateSolidBrush.Call(bottomRight)
	defer procDeleteObject.Call(light)
	defer procDeleteObject.Call(dark)

	fillRect(deviceCtx, rect{bounds.left, bounds.top, bounds.right, bounds.top + 2}, light)
	fillRect(deviceCtx, rect{bounds.left, bounds.top, bounds.left + 2, bounds.bottom}, light)
	fillRect(deviceCtx, rect{bounds.left, bounds.bottom - 2, bounds.right, bounds.bottom}, dark)
	fillRect(deviceCtx, rect{bounds.right - 2, bounds.top, bounds.right, bounds.bottom}, dark)
}

func dispatchWindowMessage(window, message, wparam, lparam uintptr) uintptr {
	c := activeChrome
	if c == nil || window != c.window {
		result, _, _ := procDefWindowProc.Call(window, message, wparam, lparam)
		return result
	}

	switch message {
	case wmSize:
		c.layout()
		return 0
	case wmEraseBkgnd:
		c.paintBackground(wparam)
		return 1
	case wmDrawItem:
		c.drawButton((*drawItemStruct)(pointerFromAddress(lparam)))
		return 1
	case wmCommand:
		c.handleCommand(wparam, lparam)
		return 0
	case wmTimer:
		c.handleTimer()
		return 0
	case wmCtlColorEdit:
		procSetTextColor.Call(wparam, colorText)
		procSetBkColor.Call(wparam, colorEdit)
		return c.editBrush
	case wmCtlColorStatic:
		procSetTextColor.Call(wparam, colorText)
		procSetBkColor.Call(wparam, colorFace)
		return c.barBrush
	case wmDestroy:
		procKillTimer.Call(window, spinnerTimer)
		procPostQuitMessage.Call(0)
		return 0
	}

	result, _, _ := procDefWindowProc.Call(window, message, wparam, lparam)
	return result
}

// dispatchEditMessage handles Enter, Escape and F5 in the URL box.
func dispatchEditMessage(window, message, wparam, lparam, subclassID, refData uintptr) uintptr {
	c := activeChrome
	if c != nil {
		switch message {
		case wmChar:
			if wparam == vkReturn || wparam == vkEscape {
				return 0
			}
		case wmKeyDown:
			if c.handleEditKey(wparam) {
				return 0
			}
		}
	}

	result, _, _ := procDefSubclassProc.Call(window, message, wparam, lparam)
	return result
}

func (c *chrome) handleEditKey(key uintptr) bool {
	switch key {
	case vkReturn:
		c.actions.navigate(windowText(c.urlBox))
	case vkEscape:
		setWindowText(c.urlBox, c.currentURL)
	case vkF5:
		if state, _, _ := procGetKeyState.Call(vkControl); state&0x8000 != 0 {
			c.actions.cacheBust()
			return true
		}
		c.actions.reload()
	default:
		return false
	}

	return true
}

// createMenu attaches the File and Help menu bar to the main window.
func (c *chrome) createMenu() {
	bar, _, _ := procCreateMenu.Call()
	fileMenu, _, _ := procCreatePopupMenu.Call()
	helpMenu, _, _ := procCreatePopupMenu.Call()

	appendMenuItem(fileMenu, idMenuExit, "Exit")
	appendMenuItem(helpMenu, idMenuUpdates, "Check for Updates")
	appendMenuItem(helpMenu, idMenuIssue, "Report an Issue")
	appendMenuItem(helpMenu, idMenuWiki, "Open Wiki")
	procAppendMenu.Call(bar, mfPopup, fileMenu, uintptr(unsafe.Pointer(utf16Pointer("File"))))
	procAppendMenu.Call(bar, mfPopup, helpMenu, uintptr(unsafe.Pointer(utf16Pointer("Help"))))
	procSetMenu.Call(c.window, bar)
}

func appendMenuItem(menu uintptr, identifier uintptr, label string) {
	procAppendMenu.Call(menu, 0, identifier, uintptr(unsafe.Pointer(utf16Pointer(label))))
}

// handleMenu runs a menu command; unknown identifiers are ignored.
func (c *chrome) handleMenu(identifier int) {
	switch identifier {
	case idMenuExit:
		procPostMessage.Call(c.window, wmClose, 0, 0)
	case idMenuUpdates:
		c.actions.openURL(releasesURL)
	case idMenuIssue:
		c.actions.openURL(issuesURL)
	case idMenuWiki:
		c.actions.openURL(wikiURL)
	}
}
