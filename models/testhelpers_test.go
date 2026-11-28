package models

import (
	"testing"

	"github.com/go-pg/pg/v10"
	uuid "github.com/satori/go.uuid"
	"github.com/webtor-io/web-ui/models/pgtest"
)

// startTestPostgres is pgtest.Start: a disposable Postgres with this repo's
// migrations applied.
func startTestPostgres(t *testing.T) *pg.DB {
	return pgtest.Start(t)
}

// createTestUser inserts a minimal row into "user" and returns the generated id.
func createTestUser(t *testing.T, db *pg.DB, email string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	_, err := db.QueryOne(pg.Scan(&id), `INSERT INTO "user" (email) VALUES (?) RETURNING user_id`, email)
	if err != nil {
		t.Fatalf("insert test user %s: %v", email, err)
	}
	return id
}
