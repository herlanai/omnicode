//go:build darwin

package main

import (
	native "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/host"
	"omnicode/internal/desktop"
	"omnicode/internal/ui"
	"time"
)

func (a *app) previewSlides(d *document) {
	if a.win == nil || d == nil || d.slides == nil {
		return
	}
	v := d.slides
	if v.window != nil {
		v.window.Show()
		return
	}
	var pane *nativeSlidePane
	w := desktop.NewWindow(desktop.WindowOptions{Title: d.name, TitleBarStyle: desktop.TitleBarHiddenInset, TrafficLightPosition: &desktop.Point{X: 12, Y: 11}, Width: 1120, Height: 760, MinWidth: 640, MinHeight: 420, Hidden: true, Content: func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Children(func() {
			childTitlebar(c, d.name, nil)
			box := ui.Box(c).Fill()
			if pane != nil {
				r := box.Bounds()
				if r.W > 0 && r.H > 0 {
					pane.place(r)
				}
			}
		})
		c.After(50 * time.Millisecond)
	}})
	v.window = w
	w.WhenReady(func() {
		preview, err := host.NewDocumentPreview(w.NativeHandle(), d.path)
		if err != nil {
			v.previewError = err.Error()
			w.Destroy()
			a.win.Invalidate()
			return
		}
		pane = &nativeSlidePane{preview: preview}
		v.previewError = ""
	})
	w.OnClosed(func() {
		if pane != nil {
			pane.close()
		}
		v.window = nil
	})
	w.Show()
}

type nativeSlidePane struct {
	preview *host.DocumentPreview
	last    ui.Rect
}

func (p *nativeSlidePane) place(r ui.Rect) {
	desktop.RunOnMain(func() {
		p.preview.Place(native.Rect{X: float64(r.X), Y: float64(r.Y), W: float64(r.W), H: float64(r.H)})
		p.last = r
	})
}
func (p *nativeSlidePane) hide()  { desktop.RunOnMain(p.preview.Hide) }
func (p *nativeSlidePane) close() { desktop.RunOnMain(p.preview.Close) }
func (a *app) embeddedSlides(c *ui.Context, d *document) {
	v := d.slides
	box := ui.Box(c.Key("native-slide-canvas")).Grow(1).FillWidth().MinHeight(0).Background(c.Theme().Surface)
	if a.win == nil {
		return
	} // Headless UI rendering does not initialize native frameworks.
	if v.pane == nil && v.previewError == "" {
		desktop.RunOnMain(func() {
			preview, err := host.NewDocumentPreview(a.win.NativeHandle(), d.path)
			if err != nil {
				v.previewError = err.Error()
				return
			}
			v.pane = &nativeSlidePane{preview: preview}
		})
	}
	if v.pane != nil {
		r := box.Bounds()
		if r.W > 0 && r.H > 0 && !a.quick && !a.filePrompt.open {
			v.pane.place(r)
		} else {
			v.pane.hide()
		}
		// Bounds is the last committed layout. Follow resize/splitter changes on
		// the next frame without recreating the document or losing its scroll position.
		c.After(50 * time.Millisecond)
	}
	if v.previewError != "" {
		box.Children(func() { ui.Text(c, v.previewError).Padding(24).Wrap() })
	}
}
