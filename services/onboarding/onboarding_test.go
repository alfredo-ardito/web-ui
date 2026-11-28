package onboarding

import (
	"time"

	"github.com/webtor-io/web-ui/models"
)

const (
	withVault = true
	paidUser  = true
	freeUser  = false
)

func progress(age time.Duration, library, watchlist, vault, stremio bool) (*models.OnboardingProgress, time.Time) {
	now := time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)
	return &models.OnboardingProgress{
		CreatedAt:    now.Add(-age),
		HasLibrary:   library,
		HasWatchlist: watchlist,
		HasVault:     vault,
		HasStremio:   stremio,
	}, now
}

// Preview is the dev-only `?onboarding=` review mode: a pristine account of the
// requested tier, past no gates. Free must show the locked rows (that is what
// the mode exists to review); paid must show every step actionable.

