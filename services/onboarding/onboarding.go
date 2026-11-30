// Package onboarding builds the activation checklist shown to freshly
// registered users on the home page.
//
// Why a checklist and not a post-signup wizard: 88% of /login hits carry a
// return-url (63% of them from the Discover auth gate), so the overwhelming
// majority of registrations happen mid-task. An interstitial would interrupt
// the very thing the user signed up to do; a passive card on the home page
// costs them nothing and is still there when they come back.
//
// Every registered user gets the card. See docs/onboarding.md.
package onboarding

import (
	"context"
	"time"

	"github.com/pkg/errors"
	uuid "github.com/satori/go.uuid"
	cs "github.com/webtor-io/common-services"

	"github.com/webtor-io/web-ui/models"
)

// ActivationWindow bounds how long the checklist follows a new account.
//
// Retention is decided early — users still inactive after two weeks are
// already lost by every cohort we have. Showing the card forever would nag the
// wrong people, so it expires instead of asking the user to dismiss it. That is
// also what keeps this feature free of a progress table, a dismiss flag and a
// GDPR export entry: nothing about the checklist is persisted.
const ActivationWindow = 14 * 24 * time.Hour

// The checklist types live in models so services/web can carry them on
// Context for the navbar counter without importing this package back.
type (
	StepKey   = models.OnboardingStepKey
	Step      = models.OnboardingStep
	Checklist = models.OnboardingChecklist
)

const (
	StepAccount  StepKey = "account"
	StepLibrary  StepKey = "library"
	StepDiscover StepKey = "discover"
	StepStremio  StepKey = "stremio"
)

// Deliberately uncached. The obvious optimisation — a short lazymap TTL, as
// user_settings does — makes the checklist lie: the user completes a step and
// the card, the counter and the modal keep showing it outstanding until the
// entry expires. A checklist that does not tick when you tick it is worse than
// an extra query.
//
// The query is cheap to skip rather than cheap to cache: accounts past the
// activation window never reach here at all (the middleware checks age from
// the session's user row), so this runs only for the narrow cohort the card is
// aimed at.
type Service struct {
	pg *cs.PG
}

func New(pg *cs.PG) *Service {
	return &Service{pg: pg}
}

// Get returns the checklist for a signed-in user, or nil when it should not be
// rendered: no DB, unknown account, account older than ActivationWindow, or
// every step is already done.
func (s *Service) Get(ctx context.Context, userID uuid.UUID, now time.Time) (*Checklist, error) {
	db := s.pg.Get()
	if db == nil {
		return nil, nil
	}
	p, err := models.GetOnboardingProgress(ctx, db, userID)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get onboarding progress")
	}
	if p == nil {
		return nil, nil
	}
	return build(p, now), nil
}

// Preview renders the checklist exactly as a freshly registered account sees
// it: pristine progress, no database, no activation-window concern. It exists
// for the dev-only `?onboarding=1` override — the real resolver is useless for
// review on a developer's own account, which is both past the activation window
// and has every step done, so the card would be nil.
func (s *Service) Preview(now time.Time) *Checklist {
	return build(&models.OnboardingProgress{CreatedAt: now}, now)
}

// build is the whole decision, kept pure so it can be tested without a DB.
func build(p *models.OnboardingProgress, now time.Time) *Checklist {
	if now.Sub(p.CreatedAt) >= ActivationWindow {
		return nil
	}

	steps := []Step{
		{
			// Always done: the goal-gradient effect — a list that is already
			// underway gets finished more often than one starting at zero.
			// It is the only step without a destination; there is nothing
			// left to do about it.
			Key:      StepAccount,
			Done:     true,
			TitleKey: "onboarding.account.title",
			DescKey:  "onboarding.account.desc",
		},
		{
			Key:      StepLibrary,
			Done:     p.HasLibrary,
			TitleKey: "onboarding.library.title",
			DescKey:  "onboarding.library.desc",
			CTAKey:   "onboarding.library.cta",
			// "/lib/", not "/library" — the route group is /lib and the index
			// is registered on "/", so the trailing slash matters. Matches the
			// navbar link.
			Path:       "/lib/",
			Async:      true,
			UmamiEvent: "onboarding-library",
		},
		{
			Key:      StepDiscover,
			Done:     p.HasWatchlist,
			TitleKey: "onboarding.discover.title",
			DescKey:  "onboarding.discover.desc",
			CTAKey:   "onboarding.discover.cta",
			Path:     "/",
			Fragment: "#discover",
			// Fragment-bearing, so no async navigation.
			Async:      false,
			UmamiEvent: "onboarding-discover",
		},
	}

	stremio := Step{
		Key:      StepStremio,
		Done:     p.HasStremio,
		TitleKey: "onboarding.stremio.title",
		DescKey:  "onboarding.stremio.desc",
		CTAKey:   "onboarding.stremio.cta",
		Path:     "/profile",
		Fragment: "#stremio",
		// Fragment-bearing, so no async navigation.
		UmamiEvent: "onboarding-stremio",
	}
	// Right after the account row: connecting the addon is the strongest
	// retention action we have measured (×9).
	rest := append([]Step{stremio}, steps[1:]...)
	steps = append(steps[:1], rest...)

	done := 0
	for i := range steps {
		if steps[i].Done {
			done++
		}
	}

	// Hide once every step is done.
	if done == len(steps) {
		return nil
	}

	return &Checklist{
		Steps: steps,
		Done:  done,
		Total: len(steps),
	}
}
