package server

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"strings"
	"time"
	"uuid"

	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/yvvlee/kirby/server/internal/conf"
	"github.com/yvvlee/kirby/server/internal/httputil"
	"github.com/yvvlee/kirby/server/proto/errs"
)

type apiRequestContextKey struct{}

// APIPrefix preserves the browser-facing /api namespace while generated
// handlers continue to use their protobuf-defined paths.
//
// Parameters: none.
// Returns: the HTTP route-rewriting filter.
// Throws: returns HTTP 404 for reserved management paths outside the public API prefix.
func APIPrefix() kratoshttp.FilterFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != "/api" && !strings.HasPrefix(request.URL.Path, "/api/") {
				if reservedManagementPath(request.URL.Path) {
					kratoshttp.DefaultErrorEncoder(writer, request, errs.ErrorNotFound("resource not found"))
					return
				}
				next.ServeHTTP(writer, request)
				return
			}
			request = request.WithContext(context.WithValue(request.Context(), apiRequestContextKey{}, true))
			if request.URL.Path == "/api" {
				next.ServeHTTP(writer, request)
				return
			}
			cloned := request.Clone(request.Context())
			cloned.URL.Path = strings.TrimPrefix(request.URL.Path, "/api")
			cloned.URL.RawPath = ""
			next.ServeHTTP(writer, cloned)
		})
	}
}

func reservedManagementPath(requestPath string) bool {
	for _, prefix := range []string{"/admin", "/auth", "/setup/status", "/setup/admin", "/invitations"} {
		if requestPath == prefix || strings.HasPrefix(requestPath, prefix+"/") {
			return true
		}
	}
	return false
}

func isAPIRequest(request *http.Request) bool {
	value, _ := request.Context().Value(apiRequestContextKey{}).(bool)
	return value
}

// HTTPBoundary records request outcomes and guards the HTTP transport boundary.
//
// Parameters: logger records requests; storage supplies the allowed direct-upload origin.
// Returns: the HTTP boundary filter.
// Throws: writes an internal-server-error response when a handler panics.
func HTTPBoundary(logger *slog.Logger, storage *conf.S3Config) kratoshttp.FilterFunc {
	policy := contentSecurityPolicy(storage)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			requestID := request.Header.Get(httputil.RequestIDHeader)
			if !httputil.ValidRequestID(requestID) {
				requestID = uuid.New().String()
			}
			request.Header.Set(httputil.RequestIDHeader, requestID)
			writer.Header().Set(httputil.RequestIDHeader, requestID)
			writer.Header().Set("X-Content-Type-Options", "nosniff")
			writer.Header().Set("Content-Security-Policy", policy)
			writer.Header().Set("Referrer-Policy", "no-referrer")
			writer.Header().Set("X-Frame-Options", "DENY")
			statusWriter := &responseStatusWriter{
				ResponseWriter: writer,
				status:         http.StatusOK,
			}
			started := time.Now()
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.ErrorContext(request.Context(), "HTTP handler panic", "request_id", requestID, "method", request.Method, "path", logRequestPath(request.URL.Path), "stack", string(debug.Stack()))
					if !statusWriter.wroteHeader {
						kratoshttp.DefaultErrorEncoder(statusWriter, request, errs.ErrorInternal("operation failed"))
					}
				}
				logger.InfoContext(request.Context(), "HTTP request", "request_id", requestID, "method", request.Method, "path", logRequestPath(request.URL.Path), "status", statusWriter.status, "duration", time.Since(started))
			}()
			next.ServeHTTP(statusWriter, request)
		})
	}
}

type responseStatusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

// WriteHeader records the first response status for request logging.
//
// Parameters: status is the HTTP status code.
// Returns: none.
// Throws: none.
func (w *responseStatusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

// Write records an implicit success status before forwarding response bytes.
//
// Parameters: body is the response payload.
// Returns: the byte count written.
// Throws: the underlying response writer error.
func (w *responseStatusWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

// Unwrap exposes the underlying ResponseWriter for http.ResponseController.
func (w *responseStatusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func logRequestPath(path string) string {
	for _, prefix := range []string{"/api/invitations/", "/invitations/"} {
		if strings.HasPrefix(path, prefix) {
			return prefix + "[redacted]"
		}
	}
	return path
}

func contentSecurityPolicy(storage *conf.S3Config) string {
	origin := storage.GetUploadEndpoint()
	if origin == "" {
		scheme := "http://"
		if storage.UseSSL() {
			scheme = "https://"
		}
		origin = scheme + storage.GetEndpoint()
	}
	imageOrigin := origin
	if publicURL := storage.GetPublicBaseUrl(); publicURL != "" {
		parsed, err := url.Parse(publicURL)
		if err != nil {
			panic("validated public base URL cannot be parsed")
		}
		imageOrigin = parsed.Scheme + "://" + parsed.Host
	}
	return "default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: " + imageOrigin + "; font-src 'self' data:; connect-src 'self' " + origin + "; worker-src 'self' blob:; form-action 'self'"
}
