package server

import (
	"fmt"
	"net/http"
	"os"

	"github.com/lpar/gzipped/v2"
)

const immutableCacheControl = "public, max-age=31536000, immutable"

// NewWebHandler opens the confined filesystem for precompressed file serving.
// Parameters: root is the static directory; empty disables web serving.
// Returns: a handler and cleanup owned by Wire.
// Throws: returns an error if the root or index is inaccessible.
func NewWebHandler(root string) (http.Handler, func(), error) {
	if root == "" {
		return nil, func() {}, nil
	}
	directory, err := os.OpenRoot(root)
	if err != nil {
		return nil, nil, fmt.Errorf("open web root: %w", err)
	}
	cleanup := func() { _ = directory.Close() }
	info, err := directory.Stat("index.html")
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("stat web index: %w", err)
	}
	if !info.Mode().IsRegular() {
		cleanup()
		return nil, nil, fmt.Errorf("web index is not a regular file")
	}
	return gzipped.FileServer(gzipped.FS(directory.FS())), cleanup, nil
}

func cacheWebFiles(files http.Handler, cacheControl string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", cacheControl)
		w.Header().Add("Vary", "Accept-Encoding")
		localized := localizedHTTPResponseWriter{
			ResponseWriter: w,
			request:        r,
		}
		files.ServeHTTP(&localized, r)
	})
}
