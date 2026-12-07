package edit

import (
	"path/filepath"
	"strconv"
	"time"

	"github.com/go-gui-org/go-edit/edit/buffer"
	"github.com/go-gui-org/go-gui/gui"
)

// EditorCfg configures an Editor widget instance.
//
// ID is the focus/state key (must be non-empty and unique per
// editor instance). The Editor manages scrolling inside its own
// viewport and never virtualizes through go-gui's Column-scroll
// mechanism (DrawCanvas caches the full draw output, which defeats
// line virtualization).
//
// Sizing selects how each axis of the viewport is set. When Sizing is
// unset, each axis follows its own dimension: a positive Width or
// Height fixes that axis at that size, and an axis with no dimension
// fills. When Sizing is set, it wins.
//
// On a Fill axis the editor takes the space its parent gives it, less
// Padding and SizeBorder, and follows parent resizes. Width or Height
// on that axis is ignored. Fit is treated as Fixed, because the editor
// has no content size. For the same reason, a parent that is sized to
// fit its content gives a Fill axis no space: give that parent a Fill
// or Fixed size.
type EditorCfg struct {
	ID               string
	Buffer           *buffer.Buffer
	Width            float32
	Height           float32
	Sizing           gui.Sizing
	Padding          gui.Padding
	SizeBorder       gui.Border
	ShowLineNumbers  bool
	ShowBracketMatch bool
	ShowWhitespace   WhitespaceMode
	AutoClosePairs   []AutoClosePair // nil = use DefaultAutoClosePairs
	EnableFolding    bool
	LineWrap         bool
	StickyScroll     bool
	StickyScrollMax  int // 0 = use default (5)
	ReadOnly         bool
	Scrollbar        ScrollbarMode
	LangConfigs      map[string]LangConfig // keyed by ".ext" or filename
	Theme            EditorTheme
	// Font, when Set, overrides the monospace TextStyle used for
	// all editor text rendering and measurement. The supplied
	// style fully replaces theme.TextStyleCodeSmall; callers are responsible for
	// providing a complete TextStyle (Family, Typeface, Size,
	// Color). The same style is used by both the draw path and
	// the cached Measurer, so any drift between them — for
	// example, mismatched Typeface or Size — produces visible
	// per-character gaps. When unset, theme.TextStyleCodeSmall is used.
	Font        gui.Opt[gui.TextStyle]
	Decorations []DecorationProvider
	Keymaps     []*Keymap         // pushed on top of DefaultKeymap
	Actions     map[string]Action // additional/override actions
	// OnFileDrop is called when a file is dragged and dropped
	// onto the editor.
	OnFileDrop func(path string, w *gui.Window)

	// OnInvalidate is called once with an InvalidateRender thunk.
	// Decoration providers that do background work should store
	// the thunk and call it when new data is ready.
	OnInvalidate func(func())

	// CursorBlinkPeriod is the half-period of the cursor blink
	// cycle (visible for one period, hidden for one period).
	// Zero uses the default (500 ms). Negative disables blink.
	CursorBlinkPeriod time.Duration

	// Now is an injectable clock used by the blink cycle. Nil
	// defaults to time.Now. Tests pass a fake clock to make blink
	// state deterministic.
	Now func() time.Time
}

// defaultBlinkPeriod is the cursor blink half-period used when
// EditorCfg.CursorBlinkPeriod is zero.
const defaultBlinkPeriod = 500 * time.Millisecond

// minBlinkPeriod is the smallest blink half-period accepted.
// Anything smaller would fire the redraw timer in a tight loop.
const minBlinkPeriod = 50 * time.Millisecond

// blinkPeriod resolves the configured blink period. Zero →
// default; negative → 0 (disabled); too-small positive →
// clamped to minBlinkPeriod.
func blinkPeriod(cfg EditorCfg) time.Duration {
	if cfg.CursorBlinkPeriod == 0 {
		return defaultBlinkPeriod
	}
	if cfg.CursorBlinkPeriod < 0 {
		return 0
	}
	return max(cfg.CursorBlinkPeriod, minBlinkPeriod)
}

// nowOf returns the current time using cfg.Now if set, else
// time.Now. Returns time.Time directly to avoid a closure
// allocation on the hot path.
func nowOf(cfg EditorCfg) time.Time {
	if cfg.Now != nil {
		return cfg.Now()
	}
	return time.Now()
}

// maxFontSize bounds the override font size to prevent a hostile
// config from triggering huge-glyph allocations.
const (
	minFontSize float32 = 1
	maxFontSize float32 = 1024
)

// sanitizeFontSize returns fallback for NaN / non-positive size,
// otherwise clamps into [minFontSize, maxFontSize].
func sanitizeFontSize(size, fallback float32) float32 {
	if size != size || size <= 0 {
		return fallback
	}
	if size > maxFontSize {
		return maxFontSize
	}
	if size < minFontSize {
		return minFontSize
	}
	return size
}

// editorMonoStyle returns the TextStyle used for all editor text
// rendering. Both the draw path and the Measurer must use this same
// style so the cached monospace advance matches rendered glyph width;
// drift between the two sites causes visible per-character gaps.
// cfg.Font, when Set, overrides theme.TextStyleCodeSmall; empty Family or invalid
// Size borrow theme.TextStyleCodeSmall so the editor never falls back to a
// proportional system font or zero-size glyphs.
func editorMonoStyle(cfg EditorCfg, theme gui.Theme) gui.TextStyle {
	if s, ok := cfg.Font.Value(); ok {
		if s.Family == "" {
			s.Family = theme.TextStyleCodeSmall.Family
		}
		s.Size = sanitizeFontSize(s.Size, theme.TextStyleCodeSmall.Size)
		return s
	}
	return theme.TextStyleCodeSmall
}

// minDimension is the smallest viewport width/height the editor will
// accept. Smaller values (including NaN/negative) are clamped up.
const minDimension float32 = 1

// maxDimension is the largest viewport width/height the editor will
// accept. Larger values (including +Inf) are clamped down.
const maxDimension float32 = 1 << 20

// sanitizeDim clamps NaN / Inf / negative / over-sized dimensions
// to a safe range. NaN is detected via `x != x`.
func sanitizeDim(x float32) float32 {
	if x != x || x < minDimension {
		return minDimension
	}
	if x > maxDimension {
		return maxDimension
	}
	return x
}

// editorSizing resolves each axis to Fill or Fixed. An unset
// cfg.Sizing is Fixed on an axis with a positive dimension and Fill on
// the others. Fit has no meaning for a widget that scrolls its own
// content, so it resolves to Fixed.
//
// The unset rule reads the caller's Width and Height, so resolve it
// before sanitizeDim raises a missing dimension to minDimension.
func editorSizing(cfg EditorCfg) gui.Sizing {
	var fillW, fillH bool
	if cfg.Sizing.IsSet() {
		fillW = cfg.Sizing.Width == gui.SizingFill
		fillH = cfg.Sizing.Height == gui.SizingFill
	} else {
		// Written as a negation so that NaN also counts as missing.
		fillW = !(cfg.Width > 0)
		fillH = !(cfg.Height > 0)
	}
	switch {
	case fillW && fillH:
		return gui.FillFill
	case fillW:
		return gui.FillFixed
	case fillH:
		return gui.FixedFill
	}
	return gui.FixedFixed
}

// fixedDims returns the size to put on a layout node. A Fill axis
// gets 0, so go-gui takes the size from the parent alone.
func fixedDims(cfg EditorCfg) (w, h float32) {
	s := editorSizing(cfg)
	if s.Width == gui.SizingFixed {
		w = cfg.Width
	}
	if s.Height == gui.SizingFixed {
		h = cfg.Height
	}
	return w, h
}

// digitCount returns the number of decimal digits in n.
// Zero-alloc alternative to len(strconv.Itoa(n)).
func digitCount(n int) int {
	if n <= 0 {
		return 1
	}
	d := 0
	for n > 0 {
		d++
		n /= 10
	}
	return d
}

// Editor returns a go-gui View rendering a scrollable monospace
// code editor backed by cfg.Buffer. If cfg.Buffer is nil, an empty
// buffer is installed so the widget never nil-derefs. Width and
// Height are clamped to a safe range. See EditorCfg.Sizing for how
// the viewport size is set.
func Editor(cfg EditorCfg) gui.View {
	return newEditor(cfg, &editorFrameData{})
}

// newEditor is Editor with a caller-supplied frame, so tests can read
// the per-frame values after a real layout pass.
func newEditor(cfg EditorCfg, frame *editorFrameData) gui.View {
	if cfg.Buffer == nil {
		cfg.Buffer = buffer.New()
	}
	// Pin the sizing first: sanitizeDim below turns a missing
	// dimension into minDimension, which would then read as Fixed.
	sizing := editorSizing(cfg)
	cfg.Sizing = sizing
	cfg.Width = sanitizeDim(cfg.Width)
	cfg.Height = sanitizeDim(cfg.Height)
	width, height := fixedDims(cfg)

	a11yLabel := editorA11YLabel(cfg)
	a11yDesc := strconv.Itoa(cfg.Buffer.LineCount()) + " lines"

	// Stable per-ID canvas ID lets go-gui's DrawCanvas cache
	// reuse tessellated output across frames whose Version hasn't
	// changed. Distinct editors get distinct cache slots. The
	// Version is mutated in-place on the canvas's shape at the end
	// of editorAmendLayout so it reflects the current frame state.
	canvasID := "edit.canvas." + cfg.ID
	canvas := gui.DrawCanvas(gui.DrawCanvasCfg{
		ID:            canvasID,
		Width:         width,
		Height:        height,
		Sizing:        sizing,
		Clip:          true,
		A11YCfg:       gui.A11YCfg{A11YLabel: a11yLabel, A11YDescription: a11yDesc},
		OnDraw:        editorOnDraw(cfg, frame),
		OnClick:       editorOnClick(cfg, frame),
		OnMouseScroll: editorOnMouseScroll(cfg, frame),
	})

	// Cursor overlay: a separate DrawCanvas with empty ID
	// (cache-bypass) so its contents re-tessellate every frame.
	// It is the top layer of the root Stack, so it sits exactly over
	// the main canvas and takes the same size. The main canvas keeps
	// its tessellation cache untouched across blink transitions,
	// while this tiny overlay (a few rects) repaints freely. It has
	// no event handlers, so mouse clicks fall through to the main
	// canvas underneath.
	cursorCanvas := gui.DrawCanvas(gui.DrawCanvasCfg{
		ID:     "",
		Width:  width,
		Height: height,
		Sizing: sizing,
		Clip:   true,
		OnDraw: editorOnDrawCursor(cfg, frame),
	})

	// The main canvas must stay the first child: AmendLayout reads
	// the viewport size and canvas origin from it.
	return gui.Stack(editorRootCfg(
		cfg, frame, a11yLabel, []gui.View{canvas, cursorCanvas}))
}

// editorRootCfg builds the config of the focusable root container.
// It is split out of Editor so tests can check the config without a
// render pass.
func editorRootCfg(
	cfg EditorCfg, frame *editorFrameData,
	a11yLabel string, content []gui.View,
) gui.ContainerCfg {
	var a11yState gui.AccessState
	if cfg.ReadOnly {
		a11yState = gui.AccessStateReadOnly
	}
	width, height := fixedDims(cfg)
	return gui.ContainerCfg{
		ID:        cfg.ID,
		Focusable: true,
		// The text is drawn on a DrawCanvas, so go-gui cannot see
		// that this container takes typed text. Without this flag the
		// platform input method never starts and CJK input cannot be
		// typed (go-gui #999). A read-only editor stays out: an active
		// input method takes keys such as Option+I on macOS for
		// composition (go-gui #393). The preedit and commit paths are
		// in updateIMEState and editorOnChar.
		AcceptsTextInput: !cfg.ReadOnly,
		Width:            width,
		Height:           height,
		Sizing:           editorSizing(cfg),
		Padding:          cfg.Padding,
		SizeBorder:       cfg.SizeBorder,
		Clip:             true,
		A11YRole:         gui.AccessRoleTextArea,
		A11YCfg:          gui.A11YCfg{A11YLabel: a11yLabel},
		A11YState:        a11yState,
		OnKeyDown:        editorOnKeyDown(cfg, frame),
		OnChar:           editorOnChar(cfg, frame),
		OnFileDrop:       editorOnFileDrop(cfg),
		AmendLayout:      editorAmendLayout(cfg, frame),
		Content:          content,
	}
}

// editorOnFileDrop returns the OnFileDrop callback for the root
// container. Returns nil when cfg.OnFileDrop is unset.
func editorOnFileDrop(cfg EditorCfg) func(gui.EventCtx) {
	if cfg.OnFileDrop == nil {
		return nil
	}
	cb := cfg.OnFileDrop
	return func(ctx gui.EventCtx) {
		if ctx.Event.FilePath == "" {
			// An empty drop is not a file we handled.
			return
		}
		cb(ctx.Event.FilePath, ctx.Window)
		// The editor took the drop; nothing above it should also
		// act on the same paths.
		ctx.Consume()
	}
}

// editorA11YLabel returns an accessibility label from the
// buffer's file path, or "Untitled" if empty.
func editorA11YLabel(cfg EditorCfg) string {
	if fp := cfg.Buffer.Props.FilePath; fp != "" {
		return filepath.Base(fp)
	}
	return "Untitled"
}
