package desktop

import (
	"context"
	"errors"
	"fmt"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/host"
)

type PageOptions struct{ Untrusted bool }
type WebViewOptions struct {
	URL  string
	Page PageOptions
}
type WebView struct {
	url    string
	state  *ui.WebViewState
	native host.WebPage
}
type browserPage interface {
	LoadURL(string) error
	Reload()
	Evaluate(string, func(any, error))
}

func (w *Window) NewWebView(o WebViewOptions) (*WebView, error) {
	if w.initialized {
		return nil, errors.New("web view must be configured before opening its window")
	}
	if w.web != nil {
		return nil, errors.New("window already owns a web view")
	}
	w.web = &WebView{url: o.URL}
	return w.web, nil
}
func (w *WebView) NativeView() *ui.WebViewState { return w.state }
func (w *WebView) Page() *WebView               { return w }
func (w *WebView) load() {
	if p, ok := w.native.(browserPage); ok {
		report(p.LoadURL(w.url))
	}
}
func (w *WebView) ReloadIgnoringCache() {
	RunOnMain(func() {
		if p, ok := w.native.(browserPage); ok {
			p.Reload()
		}
	})
}
func (w *WebView) EvalContext(ctx context.Context, script string) (any, error) {
	type result struct {
		value any
		err   error
	}
	done := make(chan result, 1)
	RunOnMain(func() {
		if p, ok := w.native.(browserPage); ok {
			p.Evaluate(script, func(v any, e error) { done <- result{v, e} })
		} else {
			done <- result{err: fmt.Errorf("webview not ready")}
		}
	})
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
