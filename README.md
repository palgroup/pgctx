# pgctx

Neutral `*pgxpool.Pool` bridge for Go HTTP services.

```go
import "github.com/palgroup/pgctx"
```

## What it does

- `pgctx.PoolFunc` — a contract: `func(ctx context.Context) (*pgxpool.Pool, error)`.
- `pgctx.Middleware(poolFunc, onErr)` — HTTP middleware that resolves a
  pool and injects it into request context.
- `pgctx.From(ctx)` / `pgctx.FromOK(ctx)` — handlers/services read the
  pool back.
- `pgctx.With(ctx, pool)` — for background workers that don't have an
  HTTP request.

## Why

Modules shouldn't know where their pool comes from. A multi-tenant
deployment resolves per-tenant pools via some registry; a single-tenant
deployment hands back one long-lived pool. Both shapes plug the same
`PoolFunc` into `pgctx.Middleware` — module code stays identical.

```go
// Standalone: one pool for all requests
poolFunc := pgctx.PoolFunc(func(_ context.Context) (*pgxpool.Pool, error) {
    return pool, nil
})

// Multi-tenant: resolve per request
poolFunc := func(ctx context.Context) (*pgxpool.Pool, error) {
    tenantID := extractTenantID(ctx)
    return registry.Get(ctx, tenantID)
}

router.Use(pgctx.Middleware(poolFunc, errorHandler))

// Handlers read the pool without knowing the topology
func handle(w http.ResponseWriter, r *http.Request) {
    pool := pgctx.From(r.Context())
    // ...
}
```

## Install

```
go get github.com/palgroup/pgctx
```

Go 1.26+ required (uses `context`, `net/http`, `github.com/jackc/pgx/v5`).

## License

MIT.
