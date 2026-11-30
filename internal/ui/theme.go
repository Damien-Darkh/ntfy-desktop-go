package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

var (
	ColorBrandTeal = color.NRGBA{R: 0x33, G: 0x85, B: 0x74, A: 0xFF}
	// ColorBrandTealDark is the primary color on Fyne's dark variant (--fyne-primary in .fyne-dark of the prototype).
	ColorBrandTealDark = color.NRGBA{R: 0x3E, G: 0xA3, B: 0x8E, A: 0xFF}
	ColorUnreadDot     = color.NRGBA{R: 0xE5, G: 0x39, B: 0x35, A: 0xFF}
	ColorPriority5     = color.NRGBA{R: 0xD3, G: 0x2F, B: 0x2F, A: 0xFF}
	ColorPriority4     = color.NRGBA{R: 0xF5, G: 0x7C, B: 0x00, A: 0xFF}
	ColorPriority3     = color.NRGBA{R: 0x1E, G: 0x88, B: 0xE5, A: 0xFF}
	ColorPriorityLow   = color.NRGBA{R: 0x9E, G: 0x9E, B: 0x9E, A: 0xFF}

	// Selected rows: teal at 14 % (light) and 25 % (dark), as in the prototype.
	colorSelectionLight = color.NRGBA{R: 0x33, G: 0x85, B: 0x74, A: 0x24}
	colorSelectionDark  = color.NRGBA{R: 0x33, G: 0x85, B: 0x74, A: 0x40}
)

type DesktopTheme struct {
	base fyne.Theme
}

func NewDesktopTheme() fyne.Theme {
	return &DesktopTheme{base: theme.DefaultTheme()}
}

func (t *DesktopTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNamePrimary:
		if variant == theme.VariantDark {
			return ColorBrandTealDark
		}
		return ColorBrandTeal
	case theme.ColorNameSelection:
		if variant == theme.VariantDark {
			return colorSelectionDark
		}
		return colorSelectionLight
	}
	return t.base.Color(name, variant)
}

func (t *DesktopTheme) Font(style fyne.TextStyle) fyne.Resource {
	return t.base.Font(style)
}

func (t *DesktopTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *DesktopTheme) Size(name fyne.ThemeSizeName) float32 {
	return t.base.Size(name)
}
