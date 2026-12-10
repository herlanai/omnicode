package editor

import (
	native "github.com/herlanai/omnigo/omniui/baseui"
	"omnicode/internal/ui"
)

func diffIcon(path string) native.IconSource {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`))
}

var diffToolbarIcons = native.DiffToolbarIcons{
	Previous: diffIcon(`<path d="m6 15 6-6 6 6"/>`),
	Next:     diffIcon(`<path d="m6 9 6 6 6-6"/>`),
	Layout:   diffIcon(`<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M12 4v16"/>`),
	Revert:   diffIcon(`<path d="M9 5 3 11l6 6M3 11h12a6 6 0 0 1 6 6v2"/>`),
	Undo:     diffIcon(`<path d="M3 4v7h7M3 11a9 9 0 1 1 3 7"/>`),
}
