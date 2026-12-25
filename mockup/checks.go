package mockup

import _ "embed"

//go:embed layoutcheck.js
var layoutCheckScript string

//go:embed standin.js
var standInScript string

//go:embed contrast.js
var contrastScript string

//go:embed showscreen.js
var showScreenScript string

// LayoutCheckScript is a page-side function to call with one argument, true
// for a phone-width window: it returns, as JSON, the layout faults on the
// shown screen ([{kind, text}], each text saying what to change).
func LayoutCheckScript() string { return layoutCheckScript }

// StandInScript fills a rendered design's empty picture slots with a
// stand-in photo, so a check can see the design with its pictures in. It
// returns, as JSON, the faults the filled pictures cause ([{kind, text}]), or
// null when there was nothing to fill.
func StandInScript() string { return standInScript }

// ContrastScript returns, as JSON, the texts on the shown screen whose
// contrast with what is behind them is below WCAG AA ([{text, ratio, need}]).
func ContrastScript() string { return contrastScript }

// ShowScreenScript is a page-side function to call with a screen id: it
// shows that screen (the first when the id is unknown) the way the kit's
// runtime does and returns the id of the screen shown, "" when the design
// has no screens.
func ShowScreenScript() string { return showScreenScript }
