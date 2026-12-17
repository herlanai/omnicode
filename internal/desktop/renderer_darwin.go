package desktop

import (
	"log"
	"os"

	"github.com/herlanai/omnigo/omniui/baseui/gpu"
	"github.com/herlanai/omnigo/omniwindow/host"
)

// Device creation, rendering and release all run on the native UI thread.
func (w *Window) configureRenderer(options *host.ContentWindowOptions) {
	if os.Getenv("OMNICODE_RENDERER") == "cpu" {
		return
	}
	device, err := gpu.Open()
	if err != nil {
		log.Printf("omnicode: Metal unavailable, using CPU rendering: %v", err)
		return
	}
	options.Renderer = device
	w.OnClosed(device.Close)
}
