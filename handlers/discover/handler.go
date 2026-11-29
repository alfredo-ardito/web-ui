package discover

import (
	"context"
	"github.com/webtor-io/web-ui/services/cache_index"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-pg/pg/v10"
	"github.com/pkg/errors"
	cs "github.com/webtor-io/common-services"
	"github.com/webtor-io/web-ui/models"
	"github.com/webtor-io/web-ui/services/auth"
	"github.com/webtor-io/web-ui/services/enrich"
	"github.com/webtor-io/web-ui/services/i18n"
	"github.com/webtor-io/web-ui/services/transcodercaps"
)

// addonView is the per-addon shape we serialize into the page bootstrap
// (window._addons). Carries the manifest snapshot we captured at add
// time so the JS client can render names + capabilities in the
// AddonHealthChip and CatalogSelector before manifests are fetched. The
// JS client lazily refreshes the snapshot via /stremio/addon-url/:id/
// refresh-snapshot when it sees a fresh manifest from an addon whose
// snapshot is missing or older than 7 days.
type addonView struct {
	ID         string     `json:"id"`
	URL        string     `json:"url"`
	Name       string     `json:"name,omitempty"`
	Logo       string     `json:"logo,omitempty"`
	ManifestID string     `json:"manifestId,omitempty"`
	Version    string     `json:"version,omitempty"`
	Resources  []string   `json:"resources,omitempty"`
	Types      []string   `json:"types,omitempty"`
	FetchedAt  *time.Time `json:"fetchedAt,omitempty"`
}

// Page is what the home page needs to start the Discover app: the account's
// addons and stream settings and the transcoder's HEVC answer. The home page
// writes it into window._addons, window._streamPrefs and window._passthrough.
type Page struct {
	Addons []addonView
	// Prefs are the account's stream settings. The page needs them to say
	// "nothing here matches what you asked for" — Discover shows every
	// stream and lets the chips do the filtering, so without them it cannot
	// tell an unwanted result from a missing one.
	Prefs streamPrefsView
	// Passthrough is what the transcoder last said about handing HEVC to
	// the player as it is (window._passthrough). "unknown" is not "off":
	// it is the time before this process heard an answer. The stream
	// modal's 4K switch reads it (lib/discover/playback.js), to promise 4K
	// HEVC only where it can play.
	Passthrough passthroughView
}

type passthroughView struct {
	HEVC string `json:"hevc"`
}

// capabilityReader is the one question Discover asks of the transcoder
// (transcodercaps.Service; nil answers Unknown).
type capabilityReader interface {
	HEVCPassthrough() transcodercaps.Answer
}

func passthroughFor(c capabilityReader) passthroughView {
	if c == nil {
		return passthroughView{HEVC: string(transcodercaps.Unknown)}
	}
	return passthroughView{HEVC: string(c.HEVCPassthrough())}
}

type streamPrefsView struct {
	// Resolutions lists the enabled buckets in the profile's vocabulary
	// (4k / 1080p / 720p / other). Empty means no preference.
	Resolutions []string `json:"resolutions"`
	Language    string   `json:"language"`
}

// enricher is the slice of enrich.Enricher the localize endpoint needs.
// Kept as an interface so the Level 2 batch worker is testable without a
// real mapper chain.
type enricher interface {
	HasMappers() bool
	LocalizeByID(ctx context.Context, videoID string, ct models.ContentType, lang string) (string, string, error)
}

type Handler struct {
	pg *cs.PG
	en *enrich.Enricher
	// ci answers which streams are already cached -- see availability.go.
	ci availabilityLookup
	// caps answers whether the transcoder passes HEVC through; see
	// Page.Passthrough.
	caps capabilityReader
}

func RegisterHandler(r *gin.Engine, pg *cs.PG, en *enrich.Enricher, index *cache_index.CacheIndex, caps *transcodercaps.Service) {
	h := &Handler{
		pg: pg,
		en: en,
	}
	if index != nil {
		h.ci = index
	}
	if caps != nil {
		h.caps = caps
	}
	r.GET("/discover", toHome)
	r.POST("/discover/localize", auth.HasAuth, h.localize)
	r.POST("/discover/reviews", auth.HasAuth, h.reviews)
	r.POST("/discover/credits", auth.HasAuth, h.credits)
	r.POST("/discover/availability", auth.HasAuth, h.availability)
	r.POST("/discover/poster", auth.HasAuth, h.savePoster)
}

// LoadPage reads the Discover bootstrap for a signed-in account. caps may be
// nil: the passthrough answer is then "unknown".
func LoadPage(ctx context.Context, db *pg.DB, u *auth.User, caps capabilityReader) (*Page, error) {
	addons, err := models.GetUserStremioAddonUrls(ctx, db, u.ID)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get addon urls")
	}

	views := make([]addonView, len(addons))
	for i, a := range addons {
		views[i] = addonView{
			ID:         a.ID.String(),
			URL:        a.Url,
			Name:       derefStr(a.Name),
			Logo:       derefStr(a.ManifestLogo),
			ManifestID: derefStr(a.ManifestID),
			Version:    derefStr(a.ManifestVersion),
			Resources:  a.ManifestResources,
			Types:      a.ManifestTypes,
			FetchedAt:  a.ManifestFetchedAt,
		}
	}

	return &Page{
		Addons:      views,
		Prefs:       streamPrefs(ctx, db, u),
		Passthrough: passthroughFor(caps),
	}, nil
}

// toHome sends an old /discover link (a bookmark, a shared title link, the
// ?setup-addons=1 deep link) to the home page, which now holds Discover, with
// its query and language prefix kept.
func toHome(c *gin.Context) {
	to := i18n.LangPath(i18n.GetLang(c), "/")
	if rq := c.Request.URL.RawQuery; rq != "" {
		to += "?" + rq
	}
	c.Redirect(http.StatusFound, to)
}

// streamPrefs reads the account's stream settings for the page. A failure
// yields no preferences, which reads as "everything is fine" — the note
// this feeds is an extra hint, never a reason to break the page.
func streamPrefs(ctx context.Context, db *pg.DB, u *auth.User) streamPrefsView {
	settings, err := models.GetUserStremioSettingsData(ctx, db, u.ID)
	if err != nil || settings == nil {
		return streamPrefsView{}
	}
	out := streamPrefsView{Language: settings.PreferredLanguage}
	for _, r := range settings.PreferredResolutions {
		if r.Enabled {
			out.Resolutions = append(out.Resolutions, r.Resolution)
		}
	}
	// Everything enabled is the same as no preference.
	if len(out.Resolutions) == len(settings.PreferredResolutions) {
		out.Resolutions = nil
	}
	return out
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
