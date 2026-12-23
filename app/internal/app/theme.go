package app

import "github.com/wailsapp/wails/v3/pkg/application"

// themeColours holds the native caption colours for one theme, already packed
// in the Win32 COLORREF order (0x00BBGGRR).
type themeColours struct {
	caption uint32
	text    uint32
	border  uint32
}

// colourref packs an sRGB hex value into the Win32 COLORREF order used by the
// DWM caption/border attributes.
func colourref(r, g, b uint32) uint32 {
	return b<<16 | g<<8 | r
}

// Values mirror the CSS design tokens in styles/app.scss so the native frame
// blends with the app instead of showing the system theme.
func lightThemeColours() themeColours {
	return themeColours{
		caption: colourref(0xFB, 0xFB, 0xFD), // --bg
		text:    colourref(0x18, 0x19, 0x1B), // --text
		border:  colourref(0xE6, 0xE7, 0xEB), // --border
	}
}

func darkThemeColours() themeColours {
	return themeColours{
		caption: colourref(0x11, 0x12, 0x14), // dark --bg
		text:    colourref(0xE7, 0xE8, 0xEA), // dark --text
		border:  colourref(0x2A, 0x2D, 0x33), // dark --border
	}
}

func windowTheme(c themeColours) *application.WindowTheme {
	caption := c.caption
	text := c.text
	border := c.border
	return &application.WindowTheme{
		TitleBarColour:  &caption,
		TitleTextColour: &text,
		BorderColour:    &border,
	}
}

// TitleBarTheme returns the caption colours applied when the window is created.
func TitleBarTheme() application.ThemeSettings {
	light := windowTheme(lightThemeColours())
	dark := windowTheme(darkThemeColours())
	return application.ThemeSettings{
		LightModeActive:   light,
		LightModeInactive: light,
		DarkModeActive:    dark,
		DarkModeInactive:  dark,
	}
}
