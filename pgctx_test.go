package pgctx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// fakePool returns a non-nil *pgxpool.Pool for tests without connecting.
// pgxpool.ParseConfig + new unused pool is enough — we never dial.
func fakePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://u:p@127.0.0.1:1/d?sslmode=disable")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// NewWithConfig is lazy; no actual connection happens until Acquire.
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

func TestWithAndFrom(t *testing.T) {
	pool := fakePool(t)
	ctx := With(context.Background(), pool)

	got := From(ctx)
	if got != pool {
		t.Errorf("From returned different pool")
	}

	got2, ok := FromOK(ctx)
	if !ok {
		t.Error("FromOK should find pool")
	}
	if got2 != pool {
		t.Error("FromOK returned different pool")
	}
}

func TestFromPanicsWhenMissing(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Error("From should panic on empty ctx")
		}
	}()
	_ = From(context.Background())
}

func TestFromOKReturnsFalse(t *testing.T) {
	_, ok := FromOK(context.Background())
	if ok {
		t.Error("FromOK should return false for empty ctx")
	}
}

func TestMiddlewareHappyPath(t *testing.T) {
	pool := fakePool(t)
	fn := func(ctx context.Context) (*pgxpool.Pool, error) {
		return pool, nil
	}

	var captured *pgxpool.Pool
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = From(r.Context())
		w.WriteHeader(http.StatusOK)
	})

	mw := Middleware(fn, nil)
	server := mw(next)

	req := httptest.NewRequest("GET", "/x", nil)
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)

	if w.Code != 200 {
		t.Errorf("status = %d, want 200", w.Code)
	}
	if captured != pool {
		t.Error("handler received different pool")
	}
}

func TestMiddlewareErrorHandler(t *testing.T) {
	sentinel := errors.New("boom")
	fn := func(ctx context.Context) (*pgxpool.Pool, error) {
		return nil, sentinel
	}

	var capturedErr error
	onErr := func(w http.ResponseWriter, r *http.Request, err error) {
		capturedErr = err
		http.Error(w, "custom", http.StatusTeapot)
	}

	mw := Middleware(fn, onErr)
	handlerRan := false
	server := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerRan = true
	}))

	req := httptest.NewRequest("GET", "/x", nil)
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)

	if handlerRan {
		t.Error("handler should not run when resolver errors")
	}
	if w.Code != http.StatusTeapot {
		t.Errorf("status = %d, want 418", w.Code)
	}
	if !errors.Is(capturedErr, sentinel) {
		t.Errorf("captured err = %v, want %v", capturedErr, sentinel)
	}
}

func TestMiddlewareDefaultError(t *testing.T) {
	fn := func(ctx context.Context) (*pgxpool.Pool, error) {
		return nil, ErrNoPool
	}
	mw := Middleware(fn, nil) // default 503
	server := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not run")
	}))

	req := httptest.NewRequest("GET", "/x", nil)
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", w.Code)
	}
}

func TestMiddlewareNilPool(t *testing.T) {
	// Adapter forgot to check — returned (nil, nil).
	fn := func(ctx context.Context) (*pgxpool.Pool, error) {
		return nil, nil
	}
	mw := Middleware(fn, nil)
	server := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not run")
	}))

	req := httptest.NewRequest("GET", "/x", nil)
	w := httptest.NewRecorder()
	server.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", w.Code)
	}
}
