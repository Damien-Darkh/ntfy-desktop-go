package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/Damien-Darkh/ntfy-desktop-go/assets"
)

// trayIconSet holds every tray icon of one style (color, light or dark).
type trayIconSet struct {
	idle       fyne.Resource
	idleUnread fyne.Resource
	dnd        fyne.Resource // Do Not Disturb: muted bell with a moon badge
	dndUnread  fyne.Resource
	problem    fyne.Resource // connection or authentication problem: warning badge
}

// buildTrayIcons loads the icons of a style and adds the unread dot variants.
func buildTrayIcons(style string) (*trayIconSet, error) {
	set := &trayIconSet{}
	var err error
	if set.idle, set.idleUnread, err = loadTrayPair(style, "idle"); err != nil {
		return nil, err
	}
	if set.dnd, set.dndUnread, err = loadTrayPair(style, "dnd"); err != nil {
		return nil, err
	}
	data, err := assets.TrayIcon(style, "error")
	if err != nil {
		return nil, err
	}
	set.problem = fyne.NewStaticResource("tray-"+style+"-error.png", data)
	return set, nil
}

// fallbackTrayIcons is used when the embedded icons cannot be read.
func fallbackTrayIcons() *trayIconSet {
	i := theme.InfoIcon()
	return &trayIconSet{idle: i, idleUnread: i, dnd: i, dndUnread: i, problem: i}
}

// loadTrayPair returns a tray icon and a copy of it with the red unread dot.
func loadTrayPair(style, state string) (plain, withDot fyne.Resource, err error) {
	data, err := assets.TrayIcon(style, state)
	if err != nil {
		return nil, nil, err
	}
	base, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}

	// Copy the icon into an editable image and draw the dot on top.
	dst := image.NewNRGBA(base.Bounds())
	draw.Draw(dst, dst.Bounds(), base, base.Bounds().Min, draw.Src)
	drawDot(dst)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, nil, err
	}
	name := "tray-" + style + "-" + state
	return fyne.NewStaticResource(name+".png", data),
		fyne.NewStaticResource(name+"-unread.png", buf.Bytes()),
		nil
}

// drawDot paints a red circle with a white ring in the top-right corner.
// A tray icon is far too small for a readable number, so the count is shown
// in the tray menu instead.
func drawDot(img *image.NRGBA) {
	b := img.Bounds()
	size := float64(b.Dx())
	cx, cy := size*0.78, size*0.22
	radius := size * 0.17
	ring := radius + size*0.03

	white := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			d2 := dx*dx + dy*dy
			switch {
			case d2 <= radius*radius:
				img.SetNRGBA(x, y, ColorUnreadDot)
			case d2 <= ring*ring:
				img.SetNRGBA(x, y, white)
			}
		}
	}
}
