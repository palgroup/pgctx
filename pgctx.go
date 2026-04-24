// Package pgctx carries a *pgxpool.Pool through request contexts.
//
// The package has no opinion on how the pool is created, cached, or routed.
// Deployments wire Middleware with any PoolFunc they like:
//
//   - Standalone single-DB: PoolFunc returns the same *pgxpool.Pool always
//   - Multi-tenant routed:  PoolFunc resolves a per-tenant pool from ctx
//   - Tests:                use With(ctx, testPool) to inject directly
//
// The module that imports pgctx sees only From(ctx) — it does not know
// whether there is one pool or many, what cache or router sits behind it,
// or even whether the DB is reached through a pooler.
package pgctx

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
)

type ctxKey struct{}

// PoolFunc returns the pool that should serve a given request context.
// It receives the request's context (which may carry tenant claims,
// tracing spans, etc.) so adapters can route accordingly.
//
// Returning (nil, err) causes Middleware to write 503 and abort the chain.
type PoolFunc func(ctx context.Context) (*pgxpool.Pool, error)

// ErrNoPool is the sentinel returned by adapters that cannot resolve a pool
// for the given context (e.g., tenant claim missing). Deployments may wrap
// or replace it.
var ErrNoPool = errors.New("pgctx: no pool for this context")

// ErrorHandler turns a PoolFunc error into an HTTP response.
// Pass nil to Middleware to use defaultErrorHandler (plain 503).
type ErrorHandler func(w http.ResponseWriter, r *http.Request, err error)

func defaultErrorHandler(w http.ResponseWriter, _ *http.Request, _ error) {
	http.Error(w, `{"error":"database_unavailable"}`, http.StatusServiceUnavailable)
}

// Middleware resolves the pool via fn and injects it into the request context.
// Modules read it back with From().
//
// If fn returns an error, onErr is called (or a 503 is written) and the
// handler chain is aborted.
func Middleware(fn PoolFunc, onErr ErrorHandler) func(http.Handler) http.Handler {
	if onErr == nil {
		onErr = defaultErrorHandler
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			pool, err := fn(r.Context())
			if err != nil {
				onErr(w, r, err)
				return
			}
			if pool == nil {
				onErr(w, r, ErrNoPool)
				return
			}
			next.ServeHTTP(w, r.WithContext(With(r.Context(), pool)))
		})
	}
}

// From extracts the pool injected by Middleware.
//
// Panics when no pool is present: a handler reaching here without one means
// the middleware chain is misconfigured, and silent failure would be worse
// than a loud boot-time smoke-test crash. Callers that must tolerate
// missing pools should use FromOK.
func From(ctx context.Context) *pgxpool.Pool {
	p, ok := FromOK(ctx)
	if !ok {
		panic("pgctx: no pool in context — did you forget pgctx.Middleware?")
	}
	return p
}

// FromOK is the non-panicking form of From.
func FromOK(ctx context.Context) (*pgxpool.Pool, bool) {
	p, ok := ctx.Value(ctxKey{}).(*pgxpool.Pool)
	return p, ok
}

// With returns a context with the given pool attached.
//
// Used by tests and by background workers that resolve the tenant from
// message payloads instead of HTTP headers: extract the tenant, get the
// pool from whatever adapter is in use, then With(ctx, pool) before
// calling service/repository code.
func With(ctx context.Context, pool *pgxpool.Pool) context.Context {
	return context.WithValue(ctx, ctxKey{}, pool)
}
