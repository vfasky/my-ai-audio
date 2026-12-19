package ui

import "github.com/egoist/mygo/ui"

const (
	AppearanceSystem = "system"
	AppearanceLight  = "light"
	AppearanceDark   = "dark"
)

// NormalizeAppearance maps unknown or empty appearance values to AppearanceSystem.
func NormalizeAppearance(s string) string {
	switch s {
	case AppearanceLight, AppearanceDark:
		return s
	default:
		return AppearanceSystem
	}
}

func resolveDark(appearance string, systemDark bool) bool {
	switch NormalizeAppearance(appearance) {
	case AppearanceLight:
		return false
	case AppearanceDark:
		return true
	default:
		return systemDark
	}
}

// palette holds semantic colors for one appearance (light or dark), tuned to
// match a luminous double-layered frosted-glass canvas over soft periwinkle
// and warm peach ambient glows, paired with solid ink pills and pastel badges.
type palette struct {
	canvas       ui.Color
	glowBlue     ui.Color
	glowPeach    ui.Color
	glowLavender ui.Color
	glowSoftWarm ui.Color

	// Double-layered glass surfaces: outer translucent tray + luminous card + crisp inner tile.
	tray         ui.Color
	trayBorder   ui.Color
	card         ui.Color
	cardBorder   ui.Color
	cardShadow   ui.Color
	tile         ui.Color
	tileBorder   ui.Color
	tileShadow   ui.Color
	dock         ui.Color
	dockBorder   ui.Color
	dockShadow   ui.Color
	dockAccentBg ui.Color
	dockAccentFg ui.Color

	// Signature warm-peach gradient hero tile & chart peak bar.
	peachTop      ui.Color
	peachMid      ui.Color
	peachBottom   ui.Color
	peachBorder   ui.Color
	barCoolTop    ui.Color
	barCoolBottom ui.Color
	barPeakTop    ui.Color
	barPeakBottom ui.Color
	barStripe     ui.Color
	barEmpty      ui.Color
	barBubbleBg   ui.Color
	barBubbleFg   ui.Color

	// Floating dictation HUD.
	hud             ui.Color
	hudBorder       ui.Color
	hudCancelBorder ui.Color

	// Controls & tracks.
	well           ui.Color
	wellBorder     ui.Color
	segTrack       ui.Color
	segSubTrack    ui.Color
	segSubActiveBg ui.Color
	segSubActiveFg ui.Color
	pill           ui.Color
	pillHover      ui.Color
	pillPressed    ui.Color
	pillBorder     ui.Color
	primaryBg      ui.Color
	primaryHover   ui.Color
	primaryPressed ui.Color
	primaryFg      ui.Color
	segActiveBg    ui.Color
	segActiveFg    ui.Color
	chipOnBg       ui.Color
	chipOnFg       ui.Color
	hairline       ui.Color
	rule           ui.Color

	// Typography.
	text   ui.Color
	subtle ui.Color
	muted  ui.Color
	faint  ui.Color

	// Accents & semantics.
	orange        ui.Color
	orangeDeep    ui.Color
	orangeSoft    ui.Color
	waveCool      ui.Color
	waveCoolDeep  ui.Color
	wavePeak      ui.Color
	wavePeakSoft  ui.Color
	blue          ui.Color
	blueSoft      ui.Color
	warnText      ui.Color
	warnIcon      ui.Color
	green         ui.Color
	greenSoft     ui.Color
	greenFeedback ui.Color
	red           ui.Color
	dangerText    ui.Color
	redSoft       ui.Color
	redHover      ui.Color
	redPressed    ui.Color
	idleDot       ui.Color
	popoverShadow ui.Color

	// Pastel tinted square icon tiles for lists and section rows.
	badgeYellow   ui.Color
	badgeYellowFg ui.Color
	badgePink     ui.Color
	badgePinkFg   ui.Color
	badgePeach    ui.Color
	badgePeachFg  ui.Color
	badgeBlue     ui.Color
	badgeBlueFg   ui.Color
	badgeMint     ui.Color
	badgeMintFg   ui.Color
}

var darkPalette = palette{
	canvas:       ui.Hex("#0A0D16"),
	glowBlue:     ui.RGBA(82, 114, 232, 0.16),
	glowPeach:    ui.RGBA(244, 136, 92, 0.12),
	glowLavender: ui.RGBA(126, 112, 234, 0.13),
	glowSoftWarm: ui.RGBA(244, 148, 108, 0.08),

	tray:         ui.RGBA(255, 255, 255, 0.045),
	trayBorder:   ui.RGBA(255, 255, 255, 0.09),
	card:         ui.RGBA(22, 26, 38, 0.80),
	cardBorder:   ui.RGBA(255, 255, 255, 0.10),
	cardShadow:   ui.RGBA(0, 0, 0, 0.38),
	tile:         ui.RGBA(17, 21, 32, 0.86),
	tileBorder:   ui.RGBA(255, 255, 255, 0.09),
	tileShadow:   ui.RGBA(0, 0, 0, 0.24),
	dock:         ui.RGBA(24, 28, 42, 0.90),
	dockBorder:   ui.RGBA(255, 255, 255, 0.14),
	dockShadow:   ui.RGBA(0, 0, 0, 0.52),
	dockAccentBg: ui.RGBA(246, 146, 102, 0.20),
	dockAccentFg: ui.Hex("#FDBA94"),

	peachTop:      ui.RGBA(244, 140, 96, 0.30),
	peachMid:      ui.RGBA(244, 140, 96, 0.12),
	peachBottom:   ui.RGBA(22, 26, 38, 0.90),
	peachBorder:   ui.RGBA(252, 182, 150, 0.24),
	barCoolTop:    ui.Hex("#7E92DE"),
	barCoolBottom: ui.Hex("#5B6DB8"),
	barPeakTop:    ui.Hex("#F29268"),
	barPeakBottom: ui.Hex("#B8623E"),
	barStripe:     ui.RGBA(255, 255, 255, 0.28),
	barEmpty:      ui.RGBA(140, 158, 218, 0.14),
	barBubbleBg:   ui.RGBA(244, 146, 102, 0.28),
	barBubbleFg:   ui.Hex("#FFE4D6"),

	hud:             ui.RGBA(20, 23, 34, 0.94),
	hudBorder:       ui.RGBA(255, 255, 255, 0.14),
	hudCancelBorder: ui.RGBA(255, 255, 255, 0.16),

	well:           ui.RGBA(13, 16, 26, 0.82),
	wellBorder:     ui.RGBA(255, 255, 255, 0.07),
	segTrack:       ui.RGBA(14, 18, 28, 0.78),
	segSubTrack:    ui.RGBA(12, 15, 24, 0.72),
	segSubActiveBg: ui.RGBA(255, 255, 255, 0.12),
	segSubActiveFg: ui.Hex("#FFFFFF"),
	pill:           ui.RGBA(255, 255, 255, 0.08),
	pillHover:      ui.RGBA(255, 255, 255, 0.14),
	pillPressed:    ui.RGBA(255, 255, 255, 0.19),
	pillBorder:     ui.RGBA(255, 255, 255, 0.10),
	primaryBg:      ui.Hex("#FFFFFF"),
	primaryHover:   ui.Hex("#ECEFF7"),
	primaryPressed: ui.Hex("#D8DEEC"),
	primaryFg:      ui.Hex("#12141C"),
	segActiveBg:    ui.Hex("#FFFFFF"),
	segActiveFg:    ui.Hex("#12141C"),
	chipOnBg:       ui.Hex("#FFFFFF"),
	chipOnFg:       ui.Hex("#12141C"),
	hairline:       ui.RGBA(255, 255, 255, 0.07),
	rule:           ui.RGBA(255, 255, 255, 0.09),

	text:   ui.Hex("#F4F6FB"),
	subtle: ui.Hex("#CBD2E2"),
	muted:  ui.Hex("#8B94A8"),
	faint:  ui.Hex("#586076"),

	orange:        ui.Hex("#F48A5E"),
	orangeDeep:    ui.Hex("#8A4326"),
	orangeSoft:    ui.RGBA(244, 138, 94, 0.16),
	waveCool:      ui.Hex("#8FA4EC"),
	waveCoolDeep:  ui.Hex("#3E4B78"),
	wavePeak:      ui.Hex("#F69C74"),
	wavePeakSoft:  ui.Hex("#9B5538"),
	blue:          ui.Hex("#4E7EF8"),
	blueSoft:      ui.RGBA(78, 126, 248, 0.18),
	warnText:      ui.Hex("#FFD2BC"),
	warnIcon:      ui.Hex("#FF9E70"),
	green:         ui.Hex("#34D399"),
	greenSoft:     ui.RGBA(52, 211, 153, 0.16),
	greenFeedback: ui.RGBA(52, 211, 153, 0.14),
	red:           ui.Hex("#FF5B55"),
	dangerText:    ui.Hex("#FF7A73"),
	redSoft:       ui.RGBA(255, 91, 85, 0.16),
	redHover:      ui.RGBA(255, 91, 85, 0.23),
	redPressed:    ui.RGBA(255, 91, 85, 0.30),
	idleDot:       ui.RGBA(200, 212, 245, 0.28),
	popoverShadow: ui.RGBA(0, 0, 0, 0.52),

	badgeYellow:   ui.RGBA(250, 204, 21, 0.18),
	badgeYellowFg: ui.Hex("#FDE047"),
	badgePink:     ui.RGBA(244, 114, 182, 0.18),
	badgePinkFg:   ui.Hex("#F9A8D4"),
	badgePeach:    ui.RGBA(251, 146, 60, 0.20),
	badgePeachFg:  ui.Hex("#FDBA74"),
	badgeBlue:     ui.RGBA(99, 142, 255, 0.20),
	badgeBlueFg:   ui.Hex("#A5BFFE"),
	badgeMint:     ui.RGBA(52, 211, 153, 0.18),
	badgeMintFg:   ui.Hex("#6EE7B7"),
}

var lightPalette = palette{
	canvas:       ui.Hex("#EFF3FA"),
	glowBlue:     ui.RGBA(178, 196, 248, 0.50),
	glowPeach:    ui.RGBA(252, 204, 174, 0.46),
	glowLavender: ui.RGBA(186, 200, 248, 0.48),
	glowSoftWarm: ui.RGBA(252, 214, 192, 0.34),

	tray:         ui.RGBA(255, 255, 255, 0.44),
	trayBorder:   ui.RGBA(255, 255, 255, 0.88),
	card:         ui.RGBA(255, 255, 255, 0.72),
	cardBorder:   ui.RGBA(255, 255, 255, 0.94),
	cardShadow:   ui.RGBA(44, 62, 112, 0.06),
	tile:         ui.RGBA(255, 255, 255, 0.88),
	tileBorder:   ui.RGBA(255, 255, 255, 0.98),
	tileShadow:   ui.RGBA(44, 62, 112, 0.045),
	dock:         ui.RGBA(255, 255, 255, 0.88),
	dockBorder:   ui.RGBA(255, 255, 255, 0.98),
	dockShadow:   ui.RGBA(34, 52, 102, 0.14),
	dockAccentBg: ui.RGBA(252, 214, 192, 0.88),
	dockAccentFg: ui.Hex("#18191E"),

	peachTop:      ui.RGBA(251, 202, 174, 0.94),
	peachMid:      ui.RGBA(254, 229, 214, 0.92),
	peachBottom:   ui.RGBA(255, 255, 255, 0.94),
	peachBorder:   ui.RGBA(255, 232, 218, 0.98),
	barCoolTop:    ui.Hex("#B8C4F0"),
	barCoolBottom: ui.Hex("#A0B0E8"),
	barPeakTop:    ui.Hex("#F6B28D"),
	barPeakBottom: ui.Hex("#FBD4BC"),
	barStripe:     ui.RGBA(255, 255, 255, 0.56),
	barEmpty:      ui.RGBA(182, 196, 236, 0.34),
	barBubbleBg:   ui.Hex("#FCD9C4"),
	barBubbleFg:   ui.Hex("#18191E"),

	hud:             ui.RGBA(255, 255, 255, 0.94),
	hudBorder:       ui.RGBA(206, 216, 236, 0.76),
	hudCancelBorder: ui.RGBA(206, 216, 236, 0.72),

	well:           ui.RGBA(244, 247, 254, 0.76),
	wellBorder:     ui.RGBA(255, 255, 255, 0.94),
	segTrack:       ui.RGBA(228, 234, 248, 0.72),
	segSubTrack:    ui.RGBA(232, 237, 249, 0.72),
	segSubActiveBg: ui.Hex("#FFFFFF"),
	segSubActiveFg: ui.Hex("#15161A"),
	pill:           ui.RGBA(255, 255, 255, 0.80),
	pillHover:      ui.RGBA(255, 255, 255, 0.98),
	pillPressed:    ui.RGBA(234, 240, 250, 0.96),
	pillBorder:     ui.RGBA(212, 220, 238, 0.72),
	primaryBg:      ui.Hex("#15161A"),
	primaryHover:   ui.Hex("#272930"),
	primaryPressed: ui.Hex("#353842"),
	primaryFg:      ui.Hex("#FFFFFF"),
	segActiveBg:    ui.Hex("#15161A"),
	segActiveFg:    ui.Hex("#FFFFFF"),
	chipOnBg:       ui.Hex("#15161A"),
	chipOnFg:       ui.Hex("#FFFFFF"),
	hairline:       ui.RGBA(148, 163, 196, 0.15),
	rule:           ui.RGBA(148, 163, 196, 0.22),

	text:   ui.Hex("#15161A"),
	subtle: ui.Hex("#4B5263"),
	muted:  ui.Hex("#788094"),
	faint:  ui.Hex("#A6AEBC"),

	orange:        ui.Hex("#E87444"),
	orangeDeep:    ui.Hex("#F8BFA2"),
	orangeSoft:    ui.RGBA(252, 216, 194, 0.62),
	waveCool:      ui.Hex("#9DB0EA"),
	waveCoolDeep:  ui.Hex("#C5D1F4"),
	wavePeak:      ui.Hex("#F08A5D"),
	wavePeakSoft:  ui.Hex("#FBCBB2"),
	blue:          ui.Hex("#3E70F7"),
	blueSoft:      ui.RGBA(62, 112, 247, 0.13),
	warnText:      ui.Hex("#8B3A18"),
	warnIcon:      ui.Hex("#D9622E"),
	green:         ui.Hex("#158E4C"),
	greenSoft:     ui.RGBA(215, 245, 228, 0.92),
	greenFeedback: ui.RGBA(218, 246, 231, 0.88),
	red:           ui.Hex("#DC3545"),
	dangerText:    ui.Hex("#C52837"),
	redSoft:       ui.RGBA(254, 226, 228, 0.88),
	redHover:      ui.RGBA(252, 206, 210, 0.94),
	redPressed:    ui.RGBA(249, 186, 192, 0.98),
	idleDot:       ui.RGBA(146, 162, 208, 0.44),
	popoverShadow: ui.RGBA(34, 52, 98, 0.15),

	badgeYellow:   ui.Hex("#FCE49E"),
	badgeYellowFg: ui.Hex("#4E3608"),
	badgePink:     ui.Hex("#F7D6E6"),
	badgePinkFg:   ui.Hex("#6B1E44"),
	badgePeach:    ui.Hex("#FCD3B0"),
	badgePeachFg:  ui.Hex("#6A2B0E"),
	badgeBlue:     ui.Hex("#D8E5FD"),
	badgeBlueFg:   ui.Hex("#204194"),
	badgeMint:     ui.Hex("#D5F3E3"),
	badgeMintFg:   ui.Hex("#135D33"),
}

var darkTheme = func() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = darkPalette.canvas
	t.Surface = ui.Hex("#161A26")
	t.SurfaceHover = ui.Hex("#212636")
	t.SurfacePressed = ui.Hex("#2A3044")
	t.Border = ui.Hex("#2D3347")
	t.Text = darkPalette.text
	t.TextMuted = darkPalette.muted
	t.Accent = darkPalette.blue
	t.AccentHover = ui.Hex("#6993FA")
	t.AccentPressed = ui.Hex("#3C6CE6")
	t.AccentText = ui.Hex("#FFFFFF")
	t.Danger = darkPalette.red
	t.Warning = ui.Hex("#F59E0B")
	t.Success = darkPalette.green
	t.Selection = ui.RGBA(78, 126, 248, 0.34)
	t.Focus = ui.RGBA(78, 126, 248, 0.55)
	t.Inverse = ui.Hex("#262B3B")
	t.InverseText = darkPalette.text
	t.Scrollbar = ui.RGBA(255, 255, 255, 0.22)
	t.Radius = 12
	return t
}()

var lightTheme = func() *ui.Theme {
	t := ui.LightTheme()
	t.Background = lightPalette.canvas
	t.Surface = ui.RGBA(255, 255, 255, 0.90)
	t.SurfaceHover = ui.Hex("#FFFFFF")
	t.SurfacePressed = ui.Hex("#E8EEF9")
	t.Border = ui.RGBA(192, 204, 228, 0.68)
	t.Text = lightPalette.text
	t.TextMuted = lightPalette.muted
	t.Accent = lightPalette.blue
	t.AccentHover = ui.Hex("#3060E8")
	t.AccentPressed = ui.Hex("#2652D2")
	t.AccentText = ui.Hex("#FFFFFF")
	t.Danger = lightPalette.red
	t.Warning = ui.Hex("#D97706")
	t.Success = lightPalette.green
	t.Selection = ui.RGBA(62, 112, 247, 0.20)
	t.Focus = ui.RGBA(62, 112, 247, 0.45)
	t.Inverse = ui.Hex("#15161A")
	t.InverseText = ui.Hex("#F4F6FB")
	t.Scrollbar = ui.RGBA(34, 52, 98, 0.18)
	t.Radius = 12
	return t
}()

func themeFor(dark bool) *ui.Theme {
	if dark {
		return darkTheme
	}
	return lightTheme
}

func paletteFor(dark bool) *palette {
	if dark {
		return &darkPalette
	}
	return &lightPalette
}

func palOf(c *ui.Context) *palette {
	return paletteFor(c.Theme().Dark)
}

func palOfPainter(p *ui.Painter) *palette {
	return paletteFor(p.Theme().Dark)
}

// drawAmbientCanvas paints the seamless edge-to-edge pastel atmospheric mesh
// behind the frosted cards: bright alabaster-blue base with gentle periwinkle
// and warm peach radial washes.
func drawAmbientCanvas(p *ui.Painter, r ui.Rect) {
	pal := palOfPainter(p)
	p.Fill(r, pal.canvas, 0)
	span := max(r.W, r.H)
	if span <= 0 {
		return
	}
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.15, Y: 0.16},
		Radius: span * 0.56,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: pal.glowBlue, At: 0},
			{Color: pal.glowBlue.Alpha(0), At: 1},
		},
	}, 0)
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.78, Y: 0.40},
		Radius: span * 0.54,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: pal.glowPeach, At: 0},
			{Color: pal.glowPeach.Alpha(0), At: 1},
		},
	}, 0)
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.24, Y: 0.86},
		Radius: span * 0.58,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: pal.glowLavender, At: 0},
			{Color: pal.glowLavender.Alpha(0), At: 1},
		},
	}, 0)
	p.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: 0.85, Y: 0.84},
		Radius: span * 0.44,
		Oklab:  true,
		Stops: []ui.GradientStop{
			{Color: pal.glowSoftWarm, At: 0},
			{Color: pal.glowSoftWarm.Alpha(0), At: 1},
		},
	}, 0)
}

func icon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
}

func solidIcon(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor">` + shapes + `</svg>`))
}

var (
	iconGrid     = icon(`<rect x="2.2" y="2.2" width="4.6" height="4.6" rx="1.2"/><rect x="9.2" y="2.2" width="4.6" height="4.6" rx="1.2"/><rect x="2.2" y="9.2" width="4.6" height="4.6" rx="1.2"/><rect x="9.2" y="9.2" width="4.6" height="4.6" rx="1.2"/>`)
	iconBarChart = icon(`<path d="M2.5 13.2h11"/><path d="M4.8 10.6V7.5M8 10.6V4.2M11.2 10.6V6.2"/>`)
	iconCube     = icon(`<path d="M8 2.2l5 2.7v6.2l-5 2.7-5-2.7V4.9z"/><path d="M3 4.9L8 7.6l5-2.7M8 7.6v6.2"/>`)
	iconTrend    = icon(`<path d="M2.5 11.2l3.6-3.6 2.4 2.4 5-5.2"/><path d="M10.2 4.8h3.3v3.3"/>`)
	iconWave     = icon(`<path d="M2 7v2M5 4.5v7M8 2.5v11M11 5v6M14 7v2"/>`)
	iconBook     = icon(`<path d="M3 3.5A1.5 1.5 0 0 1 4.5 2H13v10H4.5A1.5 1.5 0 0 0 3 13.5z"/><path d="M3 13.5A1.5 1.5 0 0 0 4.5 15H13v-3"/>`)
	iconSparkle  = icon(`<path d="M7 1.8l1.3 3.6 3.6 1.3-3.6 1.3L7 11.6 5.7 8 2.1 6.7l3.6-1.3z"/><path d="M12.5 10.3l.6 1.5 1.5.6-1.5.6-.6 1.5-.6-1.5-1.5-.6 1.5-.6z"/>`)
	iconChip     = icon(`<rect x="4" y="4" width="8" height="8" rx="1.5"/><path d="M6.5 1.8V4M9.5 1.8V4M6.5 12v2.2M9.5 12v2.2M1.8 6.5H4M1.8 9.5H4M12 6.5h2.2M12 9.5h2.2"/>`)
	iconPlay     = solidIcon(`<path d="M4.5 2.6v10.8L13 8z"/>`)
	iconArrow    = icon(`<path d="M4.5 11.5l7-7M5.5 4.5h6v6"/>`)
	iconClose    = icon(`<path d="M4.5 4.5l7 7M11.5 4.5l-7 7"/>`)
	iconWarn     = icon(`<path d="M8 2.2l6.2 11H1.8z"/><path d="M8 6.6v3.1M8 11.6v.1"/>`)
	iconLock     = icon(`<rect x="3.5" y="7" width="9" height="6.5" rx="1.5"/><path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2"/>`)
	iconBolt     = icon(`<path d="M5 5l6 6-3 2.5v-11L11 5l-6 6"/>`)
	iconPlus     = icon(`<path d="M8 3v10M3 8h10"/>`)
	iconKey      = icon(`<circle cx="5.5" cy="10.5" r="2.5"/><path d="M7.3 8.7L13 3M11 5l1.5 1.5"/>`)
	iconShield   = icon(`<path d="M8 1.8l5.2 2v4.1c0 3.1-2.2 5.4-5.2 6.3-3-0.9-5.2-3.2-5.2-6.3V3.8z"/><path d="M5.8 8l1.5 1.5 3-3"/>`)
	iconCursor   = icon(`<path d="M3.5 2.5l9 4.2-3.9 1.3-1.3 3.9z"/><path d="M8.6 8.6l3.6 3.6"/>`)
	iconCheck    = icon(`<path d="M3.5 8.4l3 3 6-6.8"/>`)
	iconInfo     = icon(`<circle cx="8" cy="8" r="6.2"/><path d="M8 7.2v4M8 4.9v.1"/>`)
	iconPower    = icon(`<path d="M8 2v5.5"/><path d="M4.8 4.2a5 5 0 1 0 6.4 0"/>`)
	iconDownload = icon(`<path d="M8 2.5v8M4.8 7.5L8 10.7l3.2-3.2M3 13.5h10"/>`)
	iconCaption  = icon(`<rect x="1.8" y="3" width="12.4" height="10" rx="2.2"/><path d="M4.5 7h3M9.5 7h2M4.5 10h2M8.5 10h3"/>`)
	iconChevron  = icon(`<path d="M4.5 6.2L8 9.8l3.5-3.6"/>`)
	iconChevronR = icon(`<path d="M6.2 4.5L9.8 8l-3.6 3.5"/>`)
	iconSliders  = icon(`<path d="M2.5 4.5h1.2M7.3 4.5h6.2M2.5 11.5h6.2M12.3 11.5h1.2"/><circle cx="5.5" cy="4.5" r="1.8"/><circle cx="10.5" cy="11.5" r="1.8"/>`)
	iconSun      = icon(`<circle cx="8" cy="8" r="3"/><path d="M8 1.8v1.6M8 12.6v1.6M1.8 8h1.6M12.6 8h1.6M3.6 3.6l1.1 1.1M11.3 11.3l1.1 1.1M12.4 3.6l-1.1 1.1M4.7 11.3l-1.1 1.1"/>`)
	iconMic      = icon(`<rect x="5.5" y="2" width="5" height="7.5" rx="2.5"/><path d="M3.5 7.5a4.5 4.5 0 0 0 9 0M8 12v2.2M5.8 14.2h4.4"/>`)
)

type pillKind int

const (
	pillSecondary pillKind = iota
	pillPrimary
	pillGhost
	pillDanger
)

// pill is the high-contrast capsule button: solid ink primary, frosted milky
// secondary, an optional leading glyph and trailing arrow.
func pill(c *ui.Context, key, label string, kind pillKind, lead, trail *ui.SVG, disabled bool) bool {
	return capsule(c, key, label, kind, lead, trail, disabled, false)
}

// smallPill is the compact capsule used inside list rows and toolbars.
func smallPill(c *ui.Context, key, label string, kind pillKind, lead *ui.SVG, disabled bool) bool {
	return capsule(c, key, label, kind, lead, nil, disabled, true)
}

func capsule(c *ui.Context, key, label string, kind pillKind, lead, trail *ui.SVG, disabled, small bool) bool {
	pal := palOf(c)
	height, padX, size, gap := float32(38), float32(18), float32(13), float32(8)
	if small {
		height, padX, size, gap = 30, 14, 12.5, 6
	}
	b := ui.ButtonBase(c.Key(key)).Height(height).PaddingX(padX).Gap(gap).Radius(height / 2).
		Shrink(0).Justify(ui.Center).Label(label).Disabled(disabled)
	hover, pressed := b.Hovered() && !disabled, b.Pressed() && !disabled
	fg := pal.text
	switch kind {
	case pillPrimary:
		fg = pal.primaryFg
		b.Background(pick(pressed, pal.primaryPressed, pick(hover, pal.primaryHover, pal.primaryBg)))
	case pillSecondary:
		b.Background(pick(pressed, pal.pillPressed, pick(hover, pal.pillHover, pal.pill))).
			Border(1, pal.pillBorder)
	case pillGhost:
		fg = pick(hover, pal.text, pal.muted)
		b.Background(pick(pressed, pal.pillPressed, pick(hover, pal.pill, ui.Transparent)))
	case pillDanger:
		fg = pal.dangerText
		b.Background(pick(pressed, pal.redPressed, pick(hover, pal.redHover, pal.redSoft)))
	}
	if disabled {
		b.Opacity(0.38)
	}
	b.TextColor(fg).Children(func() {
		if lead != nil {
			ui.Icon(c, lead).Size(size*0.9, size*0.9)
		}
		ui.Text(c, label).FontSize(size).FontWeight(500).SingleLine()
		if trail != nil {
			ui.Icon(c, trail).Size(size, size)
		}
	})
	return b.Clicked() && !disabled
}

// filterPill is the standalone capsule chip used for top-level period or
// category filtering (solid ink when selected, frosted white when unselected).
func filterPill(c *ui.Context, key, label string, active bool, lead *ui.SVG, badge string) bool {
	pal := palOf(c)
	b := ui.ButtonBase(c.Key(key)).Height(36).PaddingX(16).Gap(7).Radius(18).Shrink(0).Justify(ui.Center).Label(label)
	hover, pressed := b.Hovered(), b.Pressed()
	fg := pal.subtle
	if active {
		fg = pal.primaryFg
		b.Background(pick(pressed, pal.primaryPressed, pick(hover, pal.primaryHover, pal.primaryBg)))
	} else {
		b.Background(pick(pressed, pal.pillPressed, pick(hover, pal.pillHover, pal.pill))).
			Border(1, pal.cardBorder).Shadow(0, 4, 12, 0, pal.tileShadow)
	}
	b.TextColor(fg).Children(func() {
		if lead != nil {
			ui.Icon(c, lead).Size(13.5, 13.5)
		}
		ui.Text(c, label).FontSize(13).FontWeight(550).SingleLine()
		if badge != "" {
			bg := pick(active, ui.RGBA(255, 255, 255, 0.20), pal.orangeSoft)
			bfg := pick(active, pal.primaryFg, pal.orange)
			ui.Box(c).Height(18).PaddingX(6).Radius(9).Background(bg).Center().Children(func() {
				ui.Text(c, badge).FontSize(10.5).FontWeight(650).TextColor(bfg).SingleLine()
			})
		}
	})
	return b.Clicked()
}

// circleButton is a circular frosted icon button matching the reference header
// and card action buttons.
func circleButton(c *ui.Context, key, label, tooltip string, glyph *ui.SVG, disabled bool) bool {
	pal := palOf(c)
	b := ui.ButtonBase(c.Key(key)).Size(36, 36).Radius(18).Center().Shrink(0).
		Label(label).Tooltip(tooltip).Disabled(disabled)
	hover, pressed := b.Hovered() && !disabled, b.Pressed() && !disabled
	b.Background(pick(pressed, pal.pillPressed, pick(hover, pal.pillHover, pal.tile))).
		Border(1, pal.cardBorder).Shadow(0, 4, 14, 0, pal.tileShadow).
		TextColor(pick(hover, pal.text, pal.subtle))
	if disabled {
		b.Opacity(0.38)
	}
	b.Children(func() {
		ui.Icon(c, glyph).Size(15, 15)
	})
	return b.Clicked() && !disabled
}

func pick(cond bool, a, b ui.Color) ui.Color {
	if cond {
		return a
	}
	return b
}

// circleBadge is a crisp circular frosted icon container used on card headers
// and KPI tiles.
func circleBadge(c *ui.Context, glyph *ui.SVG, fg ui.Color) {
	pal := palOf(c)
	ui.Box(c).Size(34, 34).Radius(17).Background(pal.tile).Border(1, pal.pillBorder).Center().Shrink(0).Children(func() {
		ui.Icon(c, glyph).Size(14.5, 14.5).TextColor(fg)
	})
}

// smallCircleBadge is the compact 28px circular icon container inside KPI tiles.
func smallCircleBadge(c *ui.Context, glyph *ui.SVG, fg ui.Color) {
	pal := palOf(c)
	ui.Box(c).Size(28, 28).Radius(14).Background(pal.tile).Border(1, pal.pillBorder).Center().Shrink(0).Children(func() {
		ui.Icon(c, glyph).Size(13, 13).TextColor(fg)
	})
}

// pastelBadge is a soft pastel-tinted rounded-square icon tile used in list
// rows and grouped controls.
func pastelBadge(c *ui.Context, glyph *ui.SVG, bg, fg ui.Color) {
	ui.Box(c).Size(38, 38).Radius(13).Background(bg).Center().Shrink(0).Children(func() {
		ui.Icon(c, glyph).Size(16.5, 16.5).TextColor(fg)
	})
}

// group is a frosted translucent grouped card floating over the ambient canvas:
// a quiet section header, then rows separated by soft hairlines.
func group(c *ui.Context, key, title string, accessory func(), rows func()) {
	pal := palOf(c)
	ui.Column(c.Key(key)).Gap(10).Children(func() {
		if title != "" || accessory != nil {
			ui.Row(c).PaddingX(6).Gap(8).MinHeight(24).Children(func() {
				ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(pal.subtle).Grow(1)
				if accessory != nil {
					accessory()
				}
			})
		}
		ui.Column(c).Background(pal.card).Radius(24).Border(1, pal.cardBorder).
			Shadow(0, 10, 28, 0, pal.cardShadow).Clip().
			Dividers(1, pal.hairline).Children(rows)
	})
}

// row is one line of a group.
func row(c *ui.Context, key string, fn func()) ui.Element {
	return ui.Row(c.Key(key)).Padding(14, 18).Gap(12).MinHeight(54).Children(fn)
}

// notice is an inline frosted callout tinted by its severity.
func notice(c *ui.Context, key, text string, warn bool) {
	pal := palOf(c)
	fg, bg, border := pal.muted, pal.card, pal.cardBorder
	if warn {
		fg, bg, border = pal.warnIcon, pal.orangeSoft, pal.peachBorder
	}
	ui.Row(c.Key(key)).Padding(12, 16).Gap(10).Radius(18).Background(bg).Border(1, border).AlignItems(ui.Start).Children(func() {
		ui.Icon(c, pickIcon(warn, iconWarn, iconInfo)).Size(15, 15).TextColor(fg).Margin(2, 0, 0, 0)
		ui.Text(c, text).FontSize(12.5).LineHeight(1.45).TextColor(pick(warn, pal.warnText, pal.muted)).Grow(1)
	})
}

// statusDot is a small filled circle.
func statusDot(c *ui.Context, color ui.Color) {
	ui.Box(c).Size(7, 7).Radius(4).Background(color).Shrink(0)
}

func pickIcon(cond bool, a, b *ui.SVG) *ui.SVG {
	if cond {
		return a
	}
	return b
}
