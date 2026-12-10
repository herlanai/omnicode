// Package markdown renders documents through OmniGo's CommonMark/GFM controls.
package markdown

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	native "github.com/herlanai/omnigo/omniui/baseui"
	md "github.com/herlanai/omnigo/omniui/plugins/markdown"
	"omnicode/internal/editor"
	ui "omnicode/internal/ui"
)

type Theme struct {
	FontSize, LineHeight float32
	CodeColors           *editor.Theme
}
type Options struct {
	Anchor        string
	AnchorVersion int

	Theme     *Theme
	LoadImage func(string) (ui.ImageSource, error)
	OnLink    func(string)
}

func Slug(text string) string { return md.Slug(text) }
func FileImages(base string) func(string) (ui.ImageSource, error) {
	return func(path string) (ui.ImageSource, error) {
		u, err := url.Parse(path)
		if err != nil {
			return nil, err
		}
		if u.Scheme != "" || u.Host != "" {
			return nil, errors.New("仅加载本地图片")
		}
		resolved := u.Path
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(base, resolved)
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > 128<<20 {
			return nil, errors.New("图片过大或不是普通文件")
		}
		data, err := os.ReadFile(resolved)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(filepath.Ext(resolved), ".svg") {
			return ui.ParseSVG(data)
		}
		return ui.DecodeBitmap(data)
	}
}
func View(c *ui.Context, source string, options *Options) ui.Element {
	o := Options{}
	if options != nil {
		o = *options
	}
	state := c.Persistent("markdown-renderer", func() any { return &renderState{} }).(*renderState)
	return ui.Native(c, func(id string) *native.Element {
		config := md.Options{CopyIcon: copyIcon, FontSize: float64(c.Theme().FontSize), LineHeight: 1.5, OnLink: o.OnLink, OnCopyCode: func(code string) { c.WriteClipboard(code) }}
		if o.Theme != nil {
			config.FontSize = float64(o.Theme.FontSize)
			config.LineHeight = float64(o.Theme.LineHeight)
		}
		if o.LoadImage != nil {
			config.Image = func(key, destination, title, alt string) *native.Element {
				image, err := o.LoadImage(destination)
				if err != nil {
					return native.Text(key, alt+" · "+err.Error()).Wrap(true)
				}
				return ui.NativeImage(key, alt, image)
			}
		}
		if o.Anchor != "" && (state.anchor != o.Anchor || state.version != o.AnchorVersion) {
			config.RevealHeading = o.Anchor
			state.anchor, state.version = o.Anchor, o.AnchorVersion
		}
		view, err := state.native.View(id, source, config)
		if err != nil {
			return native.Text(id, err.Error()).Wrap(true)
		}
		return view
	})
}

type renderState struct {
	native  md.State
	anchor  string
	version int
}

var copyIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.5"><rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/></svg>`))
