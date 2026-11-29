package index

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	cs "github.com/webtor-io/common-services"
	"github.com/webtor-io/web-ui/handlers/discover"
	"github.com/webtor-io/web-ui/models"
	"github.com/webtor-io/web-ui/services/auth"
	"github.com/webtor-io/web-ui/services/metrics"
	"github.com/webtor-io/web-ui/services/transcodercaps"
	"github.com/webtor-io/web-ui/services/web"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
	"github.com/webtor-io/web-ui/services/template"
)

type Data struct {
	Instruction      string
	ContinueWatching []*models.WatchHistory
	Onboarding       *models.OnboardingChecklist
	// Discover starts the Discover app under Continue Watching. Nil (a guest,
	// or a page that is not GET /) hides the section.
	Discover *discover.Page
}

type Handler struct {
	tb   template.Builder[*web.Context]
	pg   *cs.PG
	caps *transcodercaps.Service
}

// RegisterHandler registers GET /. caps answers whether the transcoder passes
// HEVC through, which the Discover app on this page needs; nil reads as unknown.
func RegisterHandler(r *gin.Engine, tm *template.Manager[*web.Context], pg *cs.PG, caps *transcodercaps.Service) {
	h := &Handler{
		tb:   tm.MustRegisterViews("*").WithLayout("main"),
		pg:   pg,
		caps: caps,
	}
	indexable := r.Group("", web.IndexFollow())
	indexable.GET("/", h.index)
}

func (s *Handler) index(c *gin.Context) {
	instruction := strings.TrimPrefix(c.Request.URL.Path, "/")

	// A form that failed sends the visitor back here with ?err= (see
	// web.RedirectWithErrorAndPath). That URL is the state of one visit, not
	// a page: indexed, it is the home page again under a URL that carries a
	// complaint, and the stale resource links that used to land here filled a
	// search index with it. The canonical still points at the clean URL.
	if c.Query("err") != "" {
		web.Noindex(c)
	}
	errKey := ""
	var errArgs *web.ErrArgs
	if c.Query("status") == "error" && c.Query("err") != "" {
		errKey = c.Query("err")
		errArgs = web.ErrArgsFromQuery(c.Request.URL.Query())
	}

	data := &Data{Instruction: instruction}
	if user := auth.GetUserFromContext(c); user.HasAuth() {
		if db := s.pg.Get(); db != nil {
			page, err := discover.LoadPage(c.Request.Context(), db, user, s.caps)
			if err != nil {
				// The rest of the home page still works without Discover.
				log.WithError(err).Error("failed to load discover page data")
			} else {
				data.Discover = page
			}
		}
	}

	Render(c, s.tb, s.pg, http.StatusOK, data, errKey, errArgs)
}

// continueWatchingLimit is how many titles the Continue Watching ribbon holds.
// Older ones drop off the end as new ones are watched.
const continueWatchingLimit = 64

// Render answers with the home page
// under the given status, errKey (when set) shown above the form with the
// numbers in errArgs (nil for a message that quotes none). GET / is its
// 200; a resource URL that names nothing is its 404 (handlers/resource), which
// is the same page a visitor used to reach through a redirect to /?err=, now
// at the URL they asked for.
//
// tb must be able to build "index": this package registers the view, so a
// caller from another package relies on RegisterHandler having run, the same
// way handlers/resource's POST already does.
func Render(c *gin.Context, tb template.Builder[*web.Context], pg *cs.PG, status int, data *Data, errKey string, errArgs *web.ErrArgs) {
	mw := metrics.ServerTiming(c)
	t := time.Now()
	user := auth.GetUserFromContext(c)
	if user.HasAuth() {
		if db := pg.Get(); db != nil {
			data.ContinueWatching, _ = models.GetRecentlyWatched(c.Request.Context(), db, user.ID, continueWatchingLimit)
		}
	}

	db := time.Since(t)
	t = time.Now()
	ctx := web.NewContext(c).WithData(data)
	// The checklist is loaded by the onboarding middleware for every page (the
	// navbar counter needs it); the home page just renders the full card from
	// the same value, so both always agree.
	data.Onboarding = ctx.Onboarding()

	if errKey != "" {
		ctx = ctx.WithErrKey(errKey).WithErrArgs(errArgs)
	}

	// Where a slow home page spent its time before rendering, in DevTools
	// (Timing tab, next to Cloudflare's cfOrigin): the middlewares, one
	// segment per metrics.Mark, the continue-watching queries, the page
	// context. 2026-10-03 a signed-in
	// home page took seconds now and then, with nothing in the logs to say
	// which part.
	c.Header("Server-Timing", fmt.Sprintf("%s, db;dur=%.1f, ctx;dur=%.1f", mw, ms(db), ms(time.Since(t))))
	tb.Build("index").HTML(status, ctx)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
