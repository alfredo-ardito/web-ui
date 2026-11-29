package onboarding

import (
	"github.com/webtor-io/web-ui/services/claims"
)

// PaidTier reports whether the user is on any paid tier, Patreon free trials
// included — a trial grants a real tier, so tier id 0 is the only free state.
//
// Missing claims count as free.
//
// The dev-only `?onboarding=free|paid` override lives in the middleware
// (services/web.loadOnboarding → Service.Preview), not here: it has to render
// a fresh-account checklist past the age and progress gates, which a tier
// switch alone cannot do.
func PaidTier(cla *claims.Data) bool {
	if cla == nil || cla.Context == nil || cla.Context.Tier == nil {
		return false
	}
	return cla.Context.Tier.Id != 0
}
