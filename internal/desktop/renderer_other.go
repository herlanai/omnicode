//go:build !darwin

package desktop

import "github.com/herlanai/omnigo/omniwindow/host"

func (w *Window) configureRenderer(*host.ContentWindowOptions) {}
