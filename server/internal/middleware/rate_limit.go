package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"

	kratosmiddleware "github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/transport"
	kratoshttp "github.com/go-kratos/kratos/v3/transport/http"

	"github.com/yvvlee/kirby/server/internal/httputil"
	"github.com/yvvlee/kirby/server/internal/infra"
	errorsv1 "github.com/yvvlee/kirby/server/proto/errors"
)

type RateIdentity func(context.Context) string

// RateLimit enforces a distributed GCRA rate limit through the shared RateLimiter.
func RateLimit(limiter infra.RateLimiter, namespace string, quota infra.RateLimit, identity RateIdentity) kratosmiddleware.Middleware {
	return func(next kratosmiddleware.Handler) kratosmiddleware.Handler {
		return func(ctx context.Context, request any) (any, error) {
			if limiter == nil || namespace == "" || quota.Rate <= 0 || quota.Burst <= 0 || quota.Period <= 0 {
				return nil, errorsv1.ErrorInternal("rate limiting is unavailable")
			}
			key := "rate:" + namespace + ":" + digestIdentity(identity(ctx))
			result, err := limiter.Allow(ctx, key, quota)
			if err != nil {
				return nil, errorsv1.ErrorInternal("rate limiting is unavailable")
			}
			if !result.Allowed {
				return nil, errorsv1.ErrorTooManyRequests("request rate limit exceeded")
			}
			return next(ctx, request)
		}
	}
}

// ClientIdentity derives the transport peer used by anonymous rate limits.
func ClientIdentity(ctx context.Context) string {
	return clientIdentity(ctx, nil)
}

// ClientIdentityWithResolver returns a RateIdentity that resolves the effective
// client IP through trusted reverse proxies before falling back to RemoteAddr.
func ClientIdentityWithResolver(resolver *httputil.ClientIPResolver) RateIdentity {
	return func(ctx context.Context) string {
		return clientIdentity(ctx, resolver)
	}
}

func clientIdentity(ctx context.Context, resolver *httputil.ClientIPResolver) string {
	if request, ok := kratoshttp.RequestFromServerContext(ctx); ok {
		if resolver != nil {
			if addr, err := resolver.Resolve(request); err == nil {
				return addr.String()
			}
		}
		host, _, err := net.SplitHostPort(request.RemoteAddr)
		if err == nil {
			return host
		}
		return request.RemoteAddr
	}
	return "unknown"
}

// AuthorizationIdentity isolates authenticated rate limits by bearer identity.
func AuthorizationIdentity(ctx context.Context) string {
	return authorizationIdentity(ctx, nil)
}

// AuthorizationIdentityWithResolver isolates authenticated rate limits by bearer
// identity and falls back to proxy-aware client IP resolution when absent.
func AuthorizationIdentityWithResolver(resolver *httputil.ClientIPResolver) RateIdentity {
	return func(ctx context.Context) string {
		return authorizationIdentity(ctx, resolver)
	}
}

func authorizationIdentity(ctx context.Context, resolver *httputil.ClientIPResolver) string {
	if serverTransport, ok := transport.FromServerContext(ctx); ok {
		if value := serverTransport.RequestHeader().Get("Authorization"); value != "" {
			return value
		}
	}
	return clientIdentity(ctx, resolver)
}

// RuntimeIdentity groups runtime requests by the presented credential or peer IP.
func RuntimeIdentity(ctx context.Context) string {
	return runtimeIdentity(ctx, nil)
}

// RuntimeIdentityWithResolver groups runtime requests by credential and falls
// back to proxy-aware client IP resolution when absent.
func RuntimeIdentityWithResolver(resolver *httputil.ClientIPResolver) RateIdentity {
	return func(ctx context.Context) string {
		return runtimeIdentity(ctx, resolver)
	}
}

func runtimeIdentity(ctx context.Context, resolver *httputil.ClientIPResolver) string {
	if serverTransport, ok := transport.FromServerContext(ctx); ok {
		value := serverTransport.RequestHeader().Get(HTTPHeader)
		if value == "" {
			value = serverTransport.RequestHeader().Get(GRPCMetadata)
		}
		if value != "" {
			return value
		}
	}
	return clientIdentity(ctx, resolver)
}

func digestIdentity(value string) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", len(value), value)))
	return hex.EncodeToString(digest[:])
}
