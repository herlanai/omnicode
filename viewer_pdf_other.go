//go:build !darwin

package main

import (
	"github.com/herlanai/omnigo/omniui/plugins/pdf"
	"image"
)

func renderPDF(path string, index int) (*image.RGBA, int, error) { return pdf.RenderPage(path, index) }
