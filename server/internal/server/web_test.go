package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebHandlerServesOnlyEntryAndAssets(t *testing.T) {
	root := t.TempDir()
	writeWebTestFile(t, filepath.Join(root, "index.html"), "index")
	writeWebTestFile(t, filepath.Join(root, "assets", "app.js"), "asset")
	handler, cleanup, err := newWebTestServer(root)
	t.Cleanup(cleanup)
	require.NoError(t, err)

	tests := []struct {
		path         string
		status       int
		body         string
		cacheControl string
	}{
		{
			path:         "/assets/app.js",
			status:       http.StatusOK,
			body:         "asset",
			cacheControl: immutableCacheControl,
		},
		{
			path:   "/projects/example",
			status: http.StatusNotFound,
		},
		{
			path:   "/projects/example/",
			status: http.StatusNotFound,
		},
		{
			path:   "/assets/missing.js",
			status: http.StatusNotFound,
		},
		{
			path:   "/missing.js",
			status: http.StatusNotFound,
		},
		{
			path:   "/api/missing",
			status: http.StatusNotFound,
		},
		{
			path:   "/admin/missing",
			status: http.StatusNotFound,
		},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			if test.path == "/api/missing" {
				request = request.WithContext(contextWithAPIRequest(request))
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			assert.Equal(t, test.status, response.Code)
			if test.body != "" {
				assert.Equal(t, test.body, response.Body.String())
			}
			if test.status == http.StatusOK {
				assert.Equal(t, test.cacheControl, response.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestWebHandlerRejectsInvalidRootAndTraversal(t *testing.T) {
	_, _, err := NewWebHandler(filepath.Join(t.TempDir(), "missing"))
	require.ErrorContains(t, err, "open web root")

	root := t.TempDir()
	writeWebTestFile(t, filepath.Join(root, "index.html"), "index")
	handler, cleanup, err := newWebTestServer(root)
	t.Cleanup(cleanup)
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodGet, "/../secret", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	assert.Equal(t, http.StatusMovedPermanently, response.Code)
}

func TestWebStaticRangeErrorFollowsAcceptLanguage(t *testing.T) {
	root := t.TempDir()
	writeWebTestFile(t, filepath.Join(root, "index.html"), "index")
	writeWebTestFile(t, filepath.Join(root, "assets", "image.png"), "image")
	handler, cleanup, err := newWebTestServer(root)
	t.Cleanup(cleanup)
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodGet, "/assets/image.png", nil)
	request.Header.Set("Range", "bytes=20-30")
	request.Header.Set("Accept-Language", "zh-CN")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	require.Equal(t, http.StatusRequestedRangeNotSatisfiable, response.Code)
	require.Contains(t, response.Body.String(), "请求范围无效或无法满足")
}

func contextWithAPIRequest(request *http.Request) context.Context {
	return context.WithValue(request.Context(), apiRequestContextKey{}, true)
}

func writeWebTestFile(t *testing.T, filePath, contents string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(filePath), 0o755))
	require.NoError(t, os.WriteFile(filePath, []byte(contents), 0o600))
}

func TestWebHandlerDoesNotFollowAssetSymlinksOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeWebTestFile(t, filepath.Join(root, "index.html"), "index")
	writeWebTestFile(t, filepath.Join(outside, "private.js"), "private-data")
	require.NoError(t, os.Mkdir(filepath.Join(root, "assets"), 0o750))
	require.NoError(t, os.Symlink(filepath.Join(outside, "private.js"), filepath.Join(root, "assets", "app.js")))
	handler, cleanup, err := newWebTestServer(root)
	t.Cleanup(cleanup)
	require.NoError(t, err)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))

	require.NotEqual(t, http.StatusOK, response.Code)
	require.NotContains(t, response.Body.String(), "private-data")
}

func TestWebHandlerRejectsIndexSymlinkOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "private.html")
	writeWebTestFile(t, outside, "private-data")
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "index.html")))

	_, _, err := NewWebHandler(root)

	require.ErrorContains(t, err, "stat web index")
}

func TestWebPrecompressedFiles(t *testing.T) {
	root := t.TempDir()
	content := "console.log('compressed');"
	var compressed bytes.Buffer
	compressor := gzip.NewWriter(&compressed)
	_, err := compressor.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, compressor.Close())
	writeWebTestFile(t, filepath.Join(root, "index.html"), content)
	writeWebTestFile(t, filepath.Join(root, "index.html.gz"), compressed.String())
	writeWebTestFile(t, filepath.Join(root, "assets", "app.js"), content)
	writeWebTestFile(t, filepath.Join(root, "assets", "app.js.gz"), compressed.String())
	handler, cleanup, err := newWebTestServer(root)
	t.Cleanup(cleanup)
	require.NoError(t, err)
	for _, url := range []string{"/assets/app.js", "/index.html", "/"} {
		t.Run(url, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, url, nil)
			request.Header.Set("Accept-Encoding", "gzip")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			require.Equal(t, http.StatusOK, response.Code)
			assert.Equal(t, "gzip", response.Header().Get("Content-Encoding"))
			assert.Equal(t, compressed.Bytes(), response.Body.Bytes())
			assert.NotContains(t, response.Header().Get("Content-Type"), "gzip")
			request.Header.Set("Accept-Encoding", "gzip;q=0")
			plain := httptest.NewRecorder()
			handler.ServeHTTP(plain, request)
			assert.Empty(t, plain.Header().Get("Content-Encoding"))
			assert.Equal(t, content, plain.Body.String())
			assert.Contains(t, plain.Header().Values("Vary"), "Accept-Encoding")
			request.Method = http.MethodHead
			request.Header.Set("Accept-Encoding", "gzip")
			head := httptest.NewRecorder()
			handler.ServeHTTP(head, request)
			assert.Equal(t, http.StatusOK, head.Code)
			assert.Empty(t, head.Body.String())
			assert.Equal(t, "gzip", head.Header().Get("Content-Encoding"))
			request.Method = http.MethodGet
			request.Header.Set("If-Modified-Since", response.Header().Get("Last-Modified"))
			cached := httptest.NewRecorder()
			handler.ServeHTTP(cached, request)
			assert.Equal(t, http.StatusNotModified, cached.Code)
		})
	}
}

func TestWebCleanupClosesRoot(t *testing.T) {
	root := t.TempDir()
	writeWebTestFile(t, filepath.Join(root, "index.html"), "index")
	handler, cleanup, err := newWebTestServer(root)
	require.NoError(t, err)
	cleanup()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	require.NotEqual(t, http.StatusOK, response.Code)
	require.NotEqual(t, "index", response.Body.String())
}

func newWebTestServer(root string) (*kratoshttp.Server, func(), error) {
	files, cleanup, err := NewWebHandler(root)
	if err != nil {
		return nil, cleanup, err
	}
	server := kratoshttp.NewServer(
		kratoshttp.Filter(APIPrefix()),
		kratoshttp.NotFoundHandler(http.HandlerFunc(localizedNotFoundHandler)),
	)
	registerWebRoutes(server, files)
	return server, cleanup, nil
}

func TestWebRoutesRejectAPIAliasesAndWrites(t *testing.T) {
	root := t.TempDir()
	writeWebTestFile(t, filepath.Join(root, "index.html"), "index")
	handler, cleanup, err := newWebTestServer(root)
	require.NoError(t, err)
	t.Cleanup(cleanup)
	for _, path := range []string{"/api/", "/api/index.html", "/api/assets/app.js", "/projects/1", "/private.txt"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusNotFound, response.Code, path)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, response.Code)
}
