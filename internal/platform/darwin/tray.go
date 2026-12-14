//go:build darwin

package darwin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"

	"github.com/egoist/mygo"
)

// TrayState describes what the macOS menu bar icon and tooltip render.
type TrayState struct {
	Connected   bool
	Active      bool
	Stopping    bool
	DownloadBPS float64
}

// TrayActions triggers application actions from the menu bar context menu.
type TrayActions interface {
	State() TrayState
	OpenMain()
	Connect()
	Disconnect()
}

// Tray manages the macOS menu bar status item and its Liquid Glass popover.
type Tray struct {
	actions  TrayActions
	tray     *mygo.Tray
	panel    *mygo.Window
	icon     []byte
	active   bool
	stopping bool
	menuSet  bool
}

// NewTray creates the macOS menu bar status item. Call once mygo.App is ready.
func NewTray(actions TrayActions) (*Tray, error) {
	st := actions.State()
	t := &Tray{actions: actions}
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "opentj",
		Icon:           trayIcon(st.Connected, st.Active),
		IconIsTemplate: true,
		ToolTip:        "Open TJ",
	})
	if err != nil {
		return nil, err
	}
	t.tray = tray
	t.tray.OnClick(t.Toggle)
	t.tray.OnRightClick(func() {
		if t.panel != nil {
			t.panel.Close()
		}
		t.tray.SetMenu(t.menu())
		defer t.tray.SetMenu(nil)
		t.tray.PopUpMenu()
	})
	t.Refresh()
	return t, nil
}

// Toggle opens or closes the Liquid Glass tray popover (`/?view=tray`).
func (t *Tray) Toggle() {
	if t.panel != nil {
		t.panel.Close()
		return
	}
	t.panel = mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:            t.tray,
		Placement:       mygo.PlacementBottom,
		Gap:             6,
		Width:           320,
		Height:          380,
		Focusable:       true,
		Shadow:          true,
		Popover:         true,
		CornerRadius:    16,
		Vibrancy:        mygo.VibrancyPopover,
		BackgroundColor: "light-dark(#f4f7fc, #0c111a)",
		URL:             "/?view=tray",
	})
	t.panel.OnClosed(func() { t.panel = nil })
}

// ClosePanel closes the popover flyout if it is currently open.
func (t *Tray) ClosePanel() {
	if t != nil && t.panel != nil {
		t.panel.Close()
	}
}

// Refresh updates the template icon, speed title, and context menu.
func (t *Tray) Refresh() {
	if t == nil || t.tray == nil || t.actions == nil {
		return
	}
	st := t.actions.State()
	icon := trayIcon(st.Connected, st.Active)
	if !bytes.Equal(icon, t.icon) {
		t.icon = icon
		if err := t.tray.SetIcon(icon, true); err != nil {
			log.Println("tray icon:", err)
		}
	}
	if !t.menuSet || t.active != st.Active || t.stopping != st.Stopping {
		t.menuSet, t.active, t.stopping = true, st.Active, st.Stopping
		t.tray.SetMenu(t.menu())
	}
	title := ""
	if st.Active {
		value, unit := formatRateParts(st.DownloadBPS)
		title = padSpeed(value) + " " + unit
	}
	t.tray.SetTitle(title)
}

// Destroy removes the menu bar item.
func (t *Tray) Destroy() {
	if t != nil && t.tray != nil {
		t.tray.Destroy()
	}
}

func (t *Tray) menu() *mygo.Menu {
	items := []*mygo.MenuItem{
		{Label: "打开 Open TJ", Click: func(*mygo.MenuItem, *mygo.Window) { t.actions.OpenMain() }},
	}
	if t.actions.State().Active {
		items = append(items, &mygo.MenuItem{Label: "断开 VPN", Click: func(*mygo.MenuItem, *mygo.Window) { t.actions.Disconnect() }})
	} else {
		items = append(items, &mygo.MenuItem{Label: "连接 VPN", Click: func(*mygo.MenuItem, *mygo.Window) { t.actions.Connect() }})
	}
	items = append(items, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleQuit})
	return mygo.NewMenu(items)
}

func padSpeed(value string) string {
	for len(value) < 5 {
		value = "\u2007" + value
	}
	return value
}

func formatRateParts(value float64) (string, string) {
	units := []string{"B/s", "KB/s", "MB/s", "GB/s"}
	v := max(0.0, value)
	index := 0
	for v >= 1024 && index < len(units)-1 {
		v /= 1024
		index++
	}
	if index == 0 {
		return fmtInt(int(v + 0.5)), units[index]
	}
	s := trimRightZero(v)
	return s, units[index]
}

func fmtInt(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func trimRightZero(v float64) string {
	hundredths := int(v*100 + 0.5)
	whole := hundredths / 100
	frac := hundredths % 100
	if frac == 0 {
		return fmtInt(whole)
	}
	if frac%10 == 0 {
		return fmtInt(whole) + "." + fmtInt(frac/10)
	}
	if frac < 10 {
		return fmtInt(whole) + ".0" + fmtInt(frac)
	}
	return fmtInt(whole) + "." + fmtInt(frac)
}

// trayIcon draws a 32x32 template icon: solid circle when connected, ring when
// connecting, dot-in-ring when idle.
func trayIcon(connected, active bool) []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	ink := color.NRGBA{A: 255}
	cx, cy := 16.0, 16.0
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := dx*dx + dy*dy
			switch {
			case connected && d <= 11*11:
				img.SetNRGBA(x, y, ink)
			case !connected && active && d >= 8*8 && d <= 11*11:
				img.SetNRGBA(x, y, ink)
			case !connected && !active && d <= 11*11 && (d <= 6*6 || d >= 8*8):
				img.SetNRGBA(x, y, ink)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
