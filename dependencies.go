package main

import (
	"fmt"

	of "github.com/herlanai/omnifuse"
)

// Resolve the graph once per application. UI frames and worker goroutines
// receive ordinary Go values and never retain or query the DI container.
func newApp(root string) *app {
	var a *app
	_, err := of.Build(
		of.Module("documents", newFileIO, newDocumentStore, newDocumentRefresh),
		defaultPreferences, newWorkspace, of.Into(&a),
	)
	if err != nil {
		panic(fmt.Errorf("omnicode dependencies: %w", err))
	}
	if root != "" {
		a.setRoot(root)
	}
	return a
}

type documentStore struct{ files fileIO }

func newDocumentStore(files fileIO) documentStore     { return documentStore{files: files} }
func newDocumentRefresh(files fileIO) documentRefresh { return documentRefresh{files: files} }
