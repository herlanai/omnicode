package ui

import (
	"bytes"
	native "github.com/herlanai/omnigo/omniui/baseui"
	vector "github.com/herlanai/omnigo/omniui/icon"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
)

type SVG = vector.SVG
type ImageSource interface{}
type Bitmap struct{ image.Image }

func (b *Bitmap) Size() (int, int)      { r := b.Bounds(); return r.Dx(), r.Dy() }
func NewBitmap(img image.Image) *Bitmap { return &Bitmap{img} }
func DecodeBitmap(data []byte) (*Bitmap, error) {
	im, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	return NewBitmap(im), nil
}
func ParseSVG(data []byte) (*SVG, error) { return vector.ParseSVG(data) }
func MustParseSVG(data []byte) *SVG      { return vector.MustParseSVG(data) }

type ImageFit uint8

const Contain ImageFit = 0

func Icon(c *Context, s *SVG) Element {
	e := Native(c, func(id string) *native.Element {
		if s == nil {
			return native.Text(id, "")
		}
		return native.Icon(id, "", s, native.IconOptions{Size: 18})
	})
	return e
}
func NativeImage(id, label string, source ImageSource) *native.Element {
	switch v := source.(type) {
	case *SVG:
		return native.Icon(id, label, v, native.IconOptions{Size: 256})
	case image.Image:
		return native.Canvas(id, label, func(p *native.Painter, r native.Rect) {
			b := v.Bounds()
			scale := min(r.W/float64(b.Dx()), r.H/float64(b.Dy()))
			w, h := float64(b.Dx())*scale, float64(b.Dy())*scale
			p.Image(native.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, v, 0)
		}).Grow(1)
	default:
		return native.Text(id, label)
	}
}
func Image(c *Context, s ImageSource) Element {
	e := Native(c, func(id string) *native.Element { return NativeImage(id, "", s) })
	e.n.imageSource = s
	return e
}

// Fit currently supports aspect-preserving containment, the native image mode.
func (e Element) Fit(f ImageFit) Element {
	if f != Contain {
		panic("ui: unsupported image fit")
	}
	e.n.imageFit = f
	e.n.native = func(id string) *native.Element { return NativeImage(id, e.n.label, e.n.imageSource) }
	return e
}
func WebView(c *Context, v interface{ NativeView() *native.WebViewState }) Element {
	return Native(c, func(id string) *native.Element {
		s := v.NativeView()
		if s == nil {
			return native.Text(id, "正在载入预览…")
		}
		return native.WebView(id, s)
	})
}
