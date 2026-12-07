package edit

import (
	"math"
	"strings"
	"testing"

	"github.com/go-gui-org/go-edit/edit/buffer"
	"github.com/go-gui-org/go-edit/edit/internal/fakewin"
	"github.com/go-gui-org/go-gui/gui"
)

// sizedHost renders one editor inside a fixed-size Column through
// go-gui's real layout pipeline. The driver in editor_driver_test.go
// skips layout, so it cannot check sizing.
type sizedHost struct {
	w     *gui.Window
	cfg   EditorCfg
	frame *editorFrameData // frame of the latest render
	parW  float32
	parH  float32
}

func newSizedHost(t *testing.T, cfg EditorCfg, parW, parH float32) *sizedHost {
	t.Helper()
	h := &sizedHost{
		w:    gui.NewTestWindow(t, gui.WindowCfg{}),
		cfg:  cfg,
		parW: parW,
		parH: parH,
	}
	fakewin.Install(h.w)
	h.w.SetView(h.view)
	h.render()
	return h
}

func (h *sizedHost) view(_ *gui.Window) gui.View {
	h.frame = &editorFrameData{}
	return gui.Column(gui.ContainerCfg{
		Width:      h.parW,
		Height:     h.parH,
		Sizing:     gui.FixedFixed,
		Padding:    gui.NoPadding,
		SizeBorder: gui.NoBorder,
		Content:    []gui.View{newEditor(h.cfg, h.frame)},
	})
}

func (h *sizedHost) render() { h.w.TestRender(nil) }

func fillCfg(lines int) EditorCfg {
	text := strings.Repeat(strings.Repeat("x", 200)+"\n", lines)
	return EditorCfg{
		ID:         "sizing",
		Buffer:     buffer.FromBytes([]byte(text)),
		Sizing:     gui.FillFill,
		Padding:    gui.NoPadding,
		SizeBorder: gui.NoBorder,
	}
}

func (h *sizedHost) wantViewport(t *testing.T, w, ht float32) {
	t.Helper()
	if h.frame.viewW != w || h.frame.viewH != ht {
		t.Fatalf("viewport = %vx%v, want %vx%v",
			h.frame.viewW, h.frame.viewH, w, ht)
	}
}

func TestSizingFillTakesParentContentBox(t *testing.T) {
	cfg := fillCfg(5)
	cfg.LineWrap = true
	h := newSizedHost(t, cfg, 640, 480)
	h.wantViewport(t, 640, 480)
	if want := float32(640) - fakewin.Advance/2; h.frame.wrapWidth != want {
		t.Fatalf("wrapWidth = %v, want %v", h.frame.wrapWidth, want)
	}
}

func TestSizingFillSubtractsPadding(t *testing.T) {
	cfg := fillCfg(5)
	cfg.Padding = gui.PadAll(10)
	h := newSizedHost(t, cfg, 640, 480)
	h.wantViewport(t, 620, 460)
}

func TestSizingFillFollowsParentResize(t *testing.T) {
	h := newSizedHost(t, fillCfg(100), 640, 480)

	// Scroll to the far bottom-right, then shrink and grow.
	st := loadState(h.w, h.cfg.ID)
	st.Cursors[0].Cursor = buffer.Position{Line: 99, ByteCol: 200}
	st.Cursors[0].Anchor = st.Cursors[0].Cursor
	st.ScrollY, st.ScrollX = 1e6, 1e6
	storeState(h.w, h.cfg.ID, st)

	h.parW, h.parH = 320, 160
	h.render()
	h.wantViewport(t, 320, 160)
	if n := pageLines(h.frame, h.frame.viewH); n != 10 {
		t.Fatalf("pageLines = %d, want 10", n)
	}
	small := loadState(h.w, h.cfg.ID)

	h.parW, h.parH = 800, 640
	h.render()
	big := loadState(h.w, h.cfg.ID)
	// A larger viewport lowers both maximum offsets by the amount
	// the viewport grew.
	if got := small.ScrollY - big.ScrollY; got != 480 {
		t.Fatalf("ScrollY re-clamp delta = %v, want 480", got)
	}
	if got := small.ScrollX - big.ScrollX; got != 480 {
		t.Fatalf("ScrollX re-clamp delta = %v, want 480", got)
	}
}

func TestSizingFixedIgnoresParent(t *testing.T) {
	cfg := fillCfg(5)
	cfg.Sizing = gui.Sizing{} // unset
	cfg.Width, cfg.Height = 300, 200
	h := newSizedHost(t, cfg, 640, 480)
	h.wantViewport(t, 300, 200)
}

func TestSizingMixedAxes(t *testing.T) {
	cfg := fillCfg(5)
	cfg.Sizing = gui.FillFixed
	cfg.Width, cfg.Height = 300, 200
	h := newSizedHost(t, cfg, 640, 480)
	h.wantViewport(t, 640, 200)

	cfg.Sizing = gui.FixedFill
	h = newSizedHost(t, cfg, 640, 480)
	h.wantViewport(t, 300, 480)
}

// The cursor canvas is the top Stack layer. A press must pass through
// it to the main canvas.
func TestSizingClickPassesThroughCursorLayer(t *testing.T) {
	for name, sizing := range map[string]gui.Sizing{
		"fill":  gui.FillFill,
		"fixed": gui.FixedFixed,
	} {
		t.Run(name, func(t *testing.T) {
			cfg := fillCfg(10)
			cfg.Sizing = sizing
			cfg.Width, cfg.Height = 640, 480
			h := newSizedHost(t, cfg, 640, 480)
			h.w.EventFn(&gui.Event{
				Type:        gui.EventMouseDown,
				MouseButton: gui.MouseLeft,
				MouseX:      5 * fakewin.Advance,
				MouseY:      3*fakewin.LineHeight + 2,
			})
			got := loadState(h.w, cfg.ID).Cursors[0].Cursor
			if got.Line != 3 {
				t.Fatalf("cursor = %+v, want line 3", got)
			}
		})
	}
}

func TestSizingCollapsedParentIsSafe(t *testing.T) {
	cfg := fillCfg(10)
	cfg.LineWrap = true
	cfg.ShowLineNumbers = true
	cfg.Padding = gui.PadAll(50) // larger than the parent
	h := newSizedHost(t, cfg, 4, 4)
	h.wantViewport(t, minDimension, minDimension)
	st := loadState(h.w, cfg.ID)
	if st.ScrollX != st.ScrollX || st.ScrollY != st.ScrollY {
		t.Fatalf("NaN scroll: %v %v", st.ScrollX, st.ScrollY)
	}
}

func TestSizingResolvesPerAxis(t *testing.T) {
	nan := float32(math.NaN())
	var unset gui.Sizing
	for _, tc := range []struct {
		name string
		in   gui.Sizing
		w, h float32
		want gui.Sizing
	}{
		// Unset: each axis follows its own dimension.
		{"no dims", unset, 0, 0, gui.FillFill},
		{"both dims", unset, 300, 200, gui.FixedFixed},
		{"width only", unset, 300, 0, gui.FixedFill},
		{"height only", unset, 0, 200, gui.FillFixed},
		{"nan and negative", unset, nan, -1, gui.FillFill},
		{"literal reads as unset",
			gui.Sizing{Width: gui.SizingFixed}, 0, 0, gui.FillFill},
		// Explicit sizing wins over the dimensions.
		{"fit", gui.FitFit, 0, 0, gui.FixedFixed},
		{"fit fill", gui.FitFill, 0, 0, gui.FixedFill},
		{"fill fit", gui.FillFit, 0, 0, gui.FillFixed},
		{"fixed", gui.FixedFixed, 0, 0, gui.FixedFixed},
		{"fill", gui.FillFill, 300, 200, gui.FillFill},
	} {
		got := editorSizing(EditorCfg{
			Sizing: tc.in, Width: tc.w, Height: tc.h,
		})
		if got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// With no Sizing and no dimensions, the editor fills its parent.
func TestSizingDefaultFillsParent(t *testing.T) {
	cfg := fillCfg(5)
	cfg.Sizing = gui.Sizing{}
	h := newSizedHost(t, cfg, 640, 480)
	h.wantViewport(t, 640, 480)

	cfg.Width = 300 // pins the width only
	h = newSizedHost(t, cfg, 640, 480)
	h.wantViewport(t, 300, 480)
}

func TestSizingViewportRejectsBadLayout(t *testing.T) {
	cfg := EditorCfg{Sizing: gui.FillFill, Width: 300, Height: 200}
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	child := func(w, h float32) *gui.Layout {
		return &gui.Layout{Children: []gui.Layout{
			{Shape: &gui.Shape{Width: w, Height: h}},
		}}
	}
	for _, tc := range []struct {
		name   string
		layout *gui.Layout
		w, h   float32
	}{
		// With no canvas to read, the cfg size stands.
		{"nil layout", nil, 300, 200},
		{"no children", &gui.Layout{}, 300, 200},
		{"nil shape",
			&gui.Layout{Children: []gui.Layout{{}}}, 300, 200},
		{"nan", child(nan, nan), minDimension, minDimension},
		{"negative", child(-5, -5), minDimension, minDimension},
		{"inf", child(inf, inf), maxDimension, maxDimension},
	} {
		frame := &editorFrameData{}
		updateViewport(cfg, tc.layout, frame)
		if frame.viewW != tc.w || frame.viewH != tc.h {
			t.Errorf("%s: viewport = %vx%v, want %vx%v",
				tc.name, frame.viewW, frame.viewH, tc.w, tc.h)
		}
	}
}

func TestSizingFillSubtractsBorder(t *testing.T) {
	cfg := fillCfg(5)
	cfg.SizeBorder = gui.BorderPx(2)
	h := newSizedHost(t, cfg, 640, 480)
	h.wantViewport(t, 636, 476)
}

// The wheel, like a press, must pass through the cursor layer.
func TestSizingScrollPassesThroughCursorLayer(t *testing.T) {
	h := newSizedHost(t, fillCfg(100), 640, 480)
	h.w.EventFn(&gui.Event{
		Type:    gui.EventMouseScroll,
		MouseX:  100,
		MouseY:  100,
		ScrollY: -1,
	})
	if got := loadState(h.w, h.cfg.ID).ScrollY; got <= 0 {
		t.Fatalf("ScrollY = %v, want > 0", got)
	}
}

// Page keys read the laid-out height, not cfg.Height.
func TestSizingFillPageDownUsesViewport(t *testing.T) {
	h := newSizedHost(t, fillCfg(100), 640, 10*fakewin.LineHeight)
	if err := h.w.TestKey(h.cfg.ID, gui.KeyPageDown, 0); err != nil {
		t.Fatal(err)
	}
	if got := loadState(h.w, h.cfg.ID).Cursors[0].Cursor.Line; got != 10 {
		t.Fatalf("line = %d, want 10", got)
	}
}

// The scrollbar hit zone sits at the laid-out right edge.
func TestSizingFillScrollbarClickAtLaidOutEdge(t *testing.T) {
	h := newSizedHost(t, fillCfg(100), 640, 480)
	h.w.EventFn(&gui.Event{
		Type:        gui.EventMouseDown,
		MouseButton: gui.MouseLeft,
		MouseX:      640 - scrollbarWidth/2,
		MouseY:      400,
	})
	st := loadState(h.w, h.cfg.ID)
	if st.ScrollY <= 0 {
		t.Fatalf("ScrollY = %v, want > 0", st.ScrollY)
	}
	if st.Cursors[0].Cursor != (buffer.Position{}) {
		t.Fatalf("cursor moved to %+v", st.Cursors[0].Cursor)
	}
}
