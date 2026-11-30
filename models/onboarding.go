package models

import (
	"context"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/pkg/errors"
	uuid "github.com/satori/go.uuid"
)

// OnboardingStepKey identifies a checklist row.
type OnboardingStepKey string

// OnboardingStep is one checklist row, fully resolved so templates stay
// declarative. Translation keys live here rather than in markup, matching how
// tool titles, sort labels and job messages are handled elsewhere.
//
// It lives in models rather than services/onboarding because web.Context
// carries it for the navbar counter, and services/web must not import a
// service that imports it back — same reason UserSettings lives here.
type OnboardingStep struct {
	Key  OnboardingStepKey
	Done bool

	TitleKey string
	DescKey  string
	CTAKey   string

	// Path is language-agnostic; templates wrap it in langPath.
	Path     string
	Fragment string

	// Async marks links safe for data-async-target navigation. Anything with a
	// Fragment is not: async nav swaps #main and never resolves the fragment,
	// so those must be full page loads.
	Async bool

	UmamiEvent string
}

// OnboardingChecklist is nil whenever there is nothing to show.
type OnboardingChecklist struct {
	Steps []OnboardingStep
	Done  int
	Total int
}

// OnboardingProgress is the raw activation state of a single account, derived
// entirely from tables the product already writes to. There is deliberately no
// progress table: every step is detectable from its own feature's data, so the
// checklist cannot drift out of sync with reality and adds no user-keyed table
// to the GDPR export.
type OnboardingProgress struct {
	CreatedAt    time.Time `pg:"created_at"`
	HasLibrary   bool      `pg:"has_library"`
	HasWatchlist bool      `pg:"has_watchlist"`
	HasStremio   bool      `pg:"has_stremio"`
}

// GetOnboardingProgress loads activation state in one round-trip. It runs on
// every home-page render for a signed-in user, so it stays a single query and
// four of the five EXISTS hit an index on user_id: access_token has UNIQUE
// (user_id, name), library is keyed by (user_id, resource_id) and both
// watchlists by (user_id, video_id).
//
// Returns (nil, nil) when the account row is gone, so callers can treat a
// missing user the same as "nothing to show".
func GetOnboardingProgress(ctx context.Context, db *pg.DB, userID uuid.UUID) (*OnboardingProgress, error) {
	p := &OnboardingProgress{}
	_, err := db.QueryOneContext(ctx, p, `
		SELECT
			u.created_at AS created_at,
			EXISTS (SELECT 1 FROM library l WHERE l.user_id = u.user_id) AS has_library,
			(
				EXISTS (SELECT 1 FROM movie_watchlist m WHERE m.user_id = u.user_id)
				OR EXISTS (SELECT 1 FROM series_watchlist s WHERE s.user_id = u.user_id)
			) AS has_watchlist,
			EXISTS (
				SELECT 1 FROM access_token t
				WHERE t.user_id = u.user_id AND t.name = 'stremio'
			) AS has_stremio
		FROM "user" u
		WHERE u.user_id = ?
	`, userID)
	if err != nil {
		if errors.Is(err, pg.ErrNoRows) {
			return nil, nil
		}
		return nil, errors.Wrap(err, "failed to load onboarding progress")
	}
	return p, nil
}
