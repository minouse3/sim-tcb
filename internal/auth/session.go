package auth

import (
	"context"
	"net/http"
	"time"

	"github.com/alexedwards/scs/pgxstore"
	"github.com/alexedwards/scs/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

const sessionOwnerIDKey = "owner_id"

// NewSessionManager configures server-side sessions backed by PostgreSQL (pgxstore).
// Source: https://pkg.go.dev/github.com/alexedwards/scs/pgxstore
func NewSessionManager(pool *pgxpool.Pool, idleTimeout, lifetime time.Duration, cookieSecure bool) *scs.SessionManager {
	sm := scs.New()
	sm.Store = pgxstore.New(pool)
	sm.IdleTimeout = idleTimeout
	sm.Lifetime = lifetime
	sm.Cookie.Name = "sim_tcb_session"
	sm.Cookie.HttpOnly = true
	sm.Cookie.SameSite = http.SameSiteLaxMode
	sm.Cookie.Path = "/"
	sm.Cookie.Secure = cookieSecure
	return sm
}

func PutOwnerID(ctx context.Context, sm *scs.SessionManager, ownerID int32) {
	sm.Put(ctx, sessionOwnerIDKey, int(ownerID))
}

func OwnerID(ctx context.Context, sm *scs.SessionManager) (int32, bool) {
	if !sm.Exists(ctx, sessionOwnerIDKey) {
		return 0, false
	}
	id := sm.GetInt(ctx, sessionOwnerIDKey)
	if id <= 0 {
		return 0, false
	}
	return int32(id), true
}
