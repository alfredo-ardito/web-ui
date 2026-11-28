package profile

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/go-pg/pg/v10"
	"github.com/pkg/errors"
	uuid "github.com/satori/go.uuid"
	log "github.com/sirupsen/logrus"
	"github.com/urfave/cli"
	cs "github.com/webtor-io/common-services"
	"github.com/webtor-io/web-ui/models"
	at "github.com/webtor-io/web-ui/services/access_token"
	"github.com/webtor-io/web-ui/services/adminauth"
	"github.com/webtor-io/web-ui/services/api"
	"github.com/webtor-io/web-ui/services/auth"
	"github.com/webtor-io/web-ui/services/claims"
	"github.com/webtor-io/web-ui/services/common"
	"github.com/webtor-io/web-ui/services/data_export"
	"github.com/webtor-io/web-ui/services/i18n"
	"github.com/webtor-io/web-ui/services/libapi"
	"github.com/webtor-io/web-ui/services/stremio"
	ua "github.com/webtor-io/web-ui/services/url_alias"
	usettings "github.com/webtor-io/web-ui/services/user_settings"
	"github.com/webtor-io/web-ui/services/vault"
	"github.com/webtor-io/web-ui/services/web"

	"github.com/gin-gonic/gin"
	"github.com/webtor-io/web-ui/services/template"
)

// APICredentials is what a script sends as `Authorization: Bearer <key>`.
// Unlike the S3 secret the key is stored, not derived, so it is shown once per
// page render and can only be rotated, never recovered.
type APICredentials struct {
	Endpoint string
	Key      string
}

type Data struct {
	StremioAddonURL     string
	API                 *APICredentials
	APIDocsURL          string
	Devices             []DeviceItem
	AddonUrls           []models.StremioAddonUrl
	StremioSettings     *models.StremioSettingsData
	Is4KAvailable       bool
	MinBitrateFor4KMbps int64
	VaultStats          *vault.UserStats
	UserSettings        *models.UserSettings
	ErrKey              string
	DisableAPI          bool
	// IdentityEditable gates the administrator-password section: it must
	// only ever render when no external identity provider owns this
	// account's identity (auth.IdentityManagedExternally is false), never
	// when SuperTokens does. AdminPasswordActive is not used here because it
	// also requires a password to already be configured, which is exactly
	// the state this section exists to get the instance out of (setting the
	// very first password).
	IdentityEditable bool
	// PasswordSet and PasswordManagedEnv drive the password section's copy
	// and form: whether a "current password" field is needed at all, and
	// whether the form should be refused because ADMIN_PASSWORD governs it.
	PasswordSet        bool
	PasswordManagedEnv bool
}

type Handler struct {
	tb           template.Builder[*web.Context]
	ual          *ua.UrlAlias
	at           *at.AccessToken
	pg           *cs.PG
	claims       *claims.Claims
	vault        *vault.Vault
	userSettings *usettings.Service
	// restAPI holds the account's private tracker records, which the export
	// reads through rest-api's internal endpoint.
	restAPI     *api.Api
	disableAPI  bool
	apiEndpoint string
	domain      string
	adminStore  *adminauth.Store
	// identityEditable is auth.IdentityManagedExternally negated: true when
	// this deployment's own user row is the operator's identity (nothing
	// external -- SuperTokens -- owns it). The password section gates on this
	// alone rather than on AdminPasswordActive -- the latter also requires a
	// password to already exist, exactly the state the section exists to get
	// the instance out of (setting the very first password).
	//
	// The email section deliberately does NOT depend on it; see
	// emailSectionAvailable for why that condition was the wrong question.
	identityEditable bool
}

func RegisterHandler(c *cli.Context, r *gin.Engine, tm *template.Manager[*web.Context], a *auth.Auth, at *at.AccessToken, ual *ua.UrlAlias, pg *cs.PG, cl *claims.Claims, v *vault.Vault, us *usettings.Service, restAPI *api.Api) {
	h := &Handler{
		tb:               tm.MustRegisterViews("profile/*").WithLayout("main"),
		at:               at,
		ual:              ual,
		pg:               pg,
		claims:           cl,
		vault:            v,
		userSettings:     us,
		restAPI:          restAPI,
		disableAPI:       c.Bool(common.DisableAPIFlag),
		apiEndpoint:      libapi.PublicEndpoint(c),
		domain:           c.String(common.DomainFlag),
		adminStore:       a.AdminStore(),
		identityEditable: !a.IdentityManagedExternally(),
	}
	r.GET("/profile", h.get)
	gr := r.Group("/profile")
	gr.Use(auth.HasAuth)
	gr.POST("/delete", h.delete)
	gr.GET("/export", h.export)
	gr.POST("/settings", h.updateSettings)
	gr.POST("/password", h.setPassword)
}

func (s *Handler) getStremioAddonURL(c *gin.Context) (string, error) {
	at, err := s.at.GetTokenByName(c, "stremio")
	if at == nil {
		return "", err
	}
	url := fmt.Sprintf("/%s/%s/stremio/", common.AccessTokenParamName, at.Token)

	// proxy=true, as docs/stremio.md has always required and as the WebDAV
	// sibling below already does. With proxy=false the alias answered every
	// request with a 301 whose Location contained the raw access token, which
	// the Stremio client then stored and replayed on each call — putting an
	// account credential into a third-party app's config, its logs and every
	// hop in between. Proxying keeps the token server-side.
	//
	// Note for existing users: CreateOrGetURLAlias matches on the URL, so
	// rows minted before this keep proxy=false until the token is
	// regenerated. Flipping them is a separate data fix.
	al, err := s.ual.Get(c.Request.Context(), url, true)
	if err != nil {
		return "", err
	}
	return al + "/manifest.json", nil

}

// DeviceItem is one row of the profile's connected-devices list: a per-device
// API key issued through the device flow (/device).
type DeviceItem struct {
	// Name is the display label; FullName is the access_token row name the
	// revoke form posts back.
	Name      string
	FullName  string
	CreatedAt time.Time
}

// getDevices lists the device-flow keys. The account's own "api", WebDAV and
// Stremio tokens are filtered out by prefix — they have their own sections.
func (s *Handler) getDevices(c *gin.Context) ([]DeviceItem, error) {
	db := s.pg.Get()
	if db == nil {
		return nil, errors.New("database is not available")
	}
	u := auth.GetUserFromContext(c)
	tokens, err := models.ListUserAccessTokens(c.Request.Context(), db, u.ID)
	if err != nil {
		return nil, err
	}
	var out []DeviceItem
	for _, t := range tokens {
		if !strings.HasPrefix(t.Name, libapi.DeviceTokenPrefix) {
			continue
		}
		out = append(out, DeviceItem{
			Name:      strings.TrimPrefix(t.Name, libapi.DeviceTokenPrefix),
			FullName:  t.Name,
			CreatedAt: t.CreatedAt,
		})
	}
	return out, nil
}

// getAPICredentials returns the endpoint/key pair, or nil when the user has not
// issued a key yet (the profile then shows the generate button, same as S3).
func (s *Handler) getAPICredentials(c *gin.Context) (*APICredentials, error) {
	at, err := s.at.GetTokenByName(c, libapi.TokenName)
	if at == nil {
		return nil, err
	}
	return &APICredentials{
		Endpoint: s.apiEndpoint,
		Key:      at.Token.String(),
	}, nil
}

var deleteUser = func(ctx context.Context, db *pg.DB, userID uuid.UUID) error {
	return models.DeleteUser(ctx, db, userID)
}

// deletePrivateRecords deletes the private tracker records of the account
// with site uid through rest-api's internal endpoint.
var deletePrivateRecords = func(ctx context.Context, a *api.Api, uid string) error {
	_, err := a.DeletePrivateTrackers(ctx, uid)
	return err
}

// forgetVaultPledger takes the account off Vault's pledger list of every
// private resource it pledged to; nothing to do without Vault.
var forgetVaultPledger = func(ctx context.Context, v *vault.Vault, userID uuid.UUID) error {
	if v == nil {
		return nil
	}
	return v.ForgetUser(ctx, userID)
}

func (s *Handler) delete(c *gin.Context) {
	u := auth.GetUserFromContext(c)
	db := s.pg.Get()
	ctx := c.Request.Context()
	// The private tracker records and the uid on Vault's pledger lists go
	// first, while the session and the account are still there to try again
	// from: once the row is gone, nothing deletes them. Either failing stops
	// the deletion. The log names the account by its hash, never by uid.
	if err := deletePrivateRecords(ctx, s.restAPI, api.GenerateSessionIDFromUser(u)); err != nil {
		log.WithError(err).WithField("user_hash", auth.LogHash(u.ID)).Warn("account deletion: failed to delete private tracker records")
		web.RedirectWithError(c, web.NewUserError("error.generic", err))
		return
	}
	if err := forgetVaultPledger(ctx, s.vault, u.ID); err != nil {
		log.WithError(err).WithField("user_hash", auth.LogHash(u.ID)).Warn("account deletion: failed to take the account off vault pledger lists")
		web.RedirectWithError(c, web.NewUserError("error.generic", err))
		return
	}
	// End the session before the row goes: the /logout this redirects to
	// still carried it, and the auth middleware resolved it by email into a
	// fresh empty account -- deleting an account recreated it at once.
	if err := auth.EndSession(c); err != nil {
		web.RedirectWithError(c, err)
		return
	}
	if err := deleteUser(ctx, db, u.ID); err != nil {
		web.RedirectWithError(c, err)
		return
	}
	c.Redirect(http.StatusFound, "/logout")
}

// buildExport is the pure-data level: load the full user record and assemble
// the export payload. Returns nil when the authenticated user_id no longer
// exists in the DB (e.g. mid-deletion race).
func buildExport(ctx context.Context, db *pg.DB, userID uuid.UUID) (*data_export.Export, error) {
	u, err := models.GetUserByID(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, nil
	}
	return data_export.Build(ctx, db, u)
}

func (s *Handler) export(c *gin.Context) {
	u := auth.GetUserFromContext(c)
	db := s.pg.Get()
	exp, err := buildExport(c.Request.Context(), db, u.ID)
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to build data export"))
		return
	}
	if exp == nil {
		c.Redirect(http.StatusFound, "/logout")
		return
	}
	// Never a partial export: without the records there is no file at all,
	// and the user is asked to try again.
	records, err := s.restAPI.ListPrivateTrackers(c.Request.Context(), api.GenerateSessionIDFromUser(u))
	if err != nil {
		// The redirect logs only the key; the cause (an old rest-api's 404,
		// a store outage) goes here. No uid in it: the client keeps it out.
		log.WithError(err).Warn("data export: failed to read private tracker records")
		web.RedirectWithErrorAndPath(c, "/profile", web.NewUserError("error.generic", err))
		return
	}
	if records == nil {
		records = []api.PrivateTrackerRecord{}
	}
	exp.PrivateTrackers = records
	filename := fmt.Sprintf("webtor-data-export-%s.json", time.Now().UTC().Format("2006-01-02"))
	c.Header("Content-Type", "application/json; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Cache-Control", "no-store")
	enc := json.NewEncoder(c.Writer)
	enc.SetIndent("", "  ")
	if err := enc.Encode(exp); err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to write data export"))
		return
	}
}

func (s *Handler) get(c *gin.Context) {
	u := auth.GetUserFromContext(c)
	if !u.HasAuth() {
		// Preserve the path so a deep link into the profile (e.g. the Stremio
		// CTA on tool pages) lands back here after sign-in instead of the
		// default page. The #stremio fragment never reaches the server, so the
		// section anchor is lost — the block sits near the top for that reason.
		lang := i18n.GetLang(c)
		returnURL := i18n.LangPath(lang, c.Request.URL.Path)
		if rq := c.Request.URL.RawQuery; rq != "" {
			returnURL += "?" + rq
		}
		v := url.Values{"return-url": []string{returnURL}}
		c.Redirect(http.StatusFound, i18n.LangPath(lang, "/login")+"?"+v.Encode())
		return
	}
	stremioURL, err := s.getStremioAddonURL(c)
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to get stremio addon url"))
		return
	}
	// Dev-only: render the Stremio block as an account that has not generated
	// its addon URL yet. A developer's own account has one, so the pre-token
	// state — the one every new user meets — is otherwise unreviewable
	// without a second account. Same gate as the other debug switches.
	if gin.Mode() != gin.ReleaseMode && c.Query("preview") == "stremio-fresh" {
		stremioURL = ""
	}
	apiCreds, err := s.getAPICredentials(c)
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to get api credentials"))
		return
	}

	devices, err := s.getDevices(c)
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to get devices"))
		return
	}

	db := s.pg.Get()

	// Get user addon URLs
	addonUrls, err := models.GetAllUserStremioAddonUrls(c.Request.Context(), db, u.ID)
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to get user addon urls"))
		return
	}

	// Get Stremio settings. When the user has never saved settings, prefill
	// the preferred language with the current UI language so the dropdown
	// shows a sensible default — saving the form locks it in.
	existingSS, err := models.GetUserStremioSettings(c.Request.Context(), db, u.ID)
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to get stremio settings"))
		return
	}
	var ss *models.StremioSettingsData
	if existingSS == nil {
		ss = models.GetDefaultStremioSettings()
		if l := stremio.LanguageByCode(i18n.GetLang(c)); l != nil {
			ss.PreferredLanguage = l.Code
		}
	} else {
		ss = existingSS.Settings
	}

	// Get vault statistics if vault service is available
	var vaultStats *vault.UserStats
	if s.vault != nil {
		vaultStats, _, err = s.vault.GetUserStats(c.Request.Context(), u)
		if err != nil {
			_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to get vault user stats"))
			return
		}
	}

	// Per-user preferences (adult-content visibility, etc). Missing row
	// falls through to Default() — the toggle renders unchecked.
	userSettings, err := s.userSettings.Get(c.Request.Context(), u.ID)
	if err != nil {
		_ = c.AbortWithError(http.StatusInternalServerError, errors.Wrap(err, "failed to get user settings"))
		return
	}

	s.tb.Build("profile/get").HTML(http.StatusOK, web.NewContext(c).WithData(&Data{
		StremioAddonURL:    stremioURL,
		API:                apiCreds,
		APIDocsURL:         s.apiEndpoint + "/docs/index.html",
		Devices:            devices,
		AddonUrls:          addonUrls,
		StremioSettings:    ss,
		VaultStats:         vaultStats,
		UserSettings:       userSettings,
		ErrKey:             c.Query("err"),
		DisableAPI:         s.disableAPI,
		IdentityEditable:   s.identityEditable,
		PasswordSet:        s.adminStore != nil && s.adminStore.IsConfigured(c.Request.Context()),
		PasswordManagedEnv: s.adminStore != nil && s.adminStore.ManagedByEnv(),
	}))
}

// setPassword sets or changes the single administrator password. Changing an
// existing password requires the current one: otherwise a stolen session
// converts into a permanent takeover.
//
// The !s.identityEditable check is defense in depth, not the only thing
// standing between this route and webtor.io: adminauth's Postgres repo
// already scopes every read/write to the literal "email = 'admin'" row that
// only the local auto-admin flow ever creates, so on production Set would
// fail closed (0 rows affected) even without this check. But that
// protection lives one file away and depends on no real account ever having
// that email; checking identityEditable here means the route refuses
// outright instead of relying on that coincidence.
func (s *Handler) setPassword(c *gin.Context) {
	if s.adminStore == nil || !s.identityEditable {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	ctx := c.Request.Context()
	if s.adminStore.ManagedByEnv() {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	// Both refusals go through RedirectWithError, like the rest of this file:
	// it answers X-Return-Url rather than a hardcoded /profile (so the language
	// prefix and the page the visitor was on survive), sets status=error beside
	// the key, and answers JSON to a caller that asked for it. Hand-built
	// "?err=" redirects did none of that.
	if s.adminStore.IsConfigured(ctx) && !s.adminStore.Verify(ctx, c.PostForm("current")) {
		web.RedirectWithError(c, web.NewUserError("auth.password.wrongCurrent",
			errors.New("current password did not match")))
		return
	}
	if err := s.adminStore.Set(ctx, c.PostForm("new")); err != nil {
		if errors.Is(err, adminauth.ErrTooShort) {
			web.RedirectWithError(c, web.NewUserError("auth.password.tooShort", err))
			return
		}
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	// Setting the first password flips adminStore.IsConfigured() to true for
	// every request from now on, including this visitor's very next one. If
	// this session isn't also marked admin-authenticated here (the same mark
	// handlers/auth/handler.go's passwordLogin sets), the person who just set
	// the password immediately looks unauthenticated to auth.AdminPasswordActive
	// and gets bounced to the login form on the redirect below.
	session := sessions.Default(c)
	session.Set(auth.AdminSessionKey, true)
	if err := session.Save(); err != nil {
		c.AbortWithStatus(http.StatusInternalServerError)
		return
	}
	// Same answer every other form on this page gives: the async layer reads
	// status/message off the redirect it lands on and raises the toast. A
	// bare redirect to /profile left the page reloading whole and saying
	// nothing, which is how a form that worked still looked like one that
	// had not.
	web.RedirectWithSuccessAndMessage(c, "toast.passwordSet")
}

// updateSettings persists the toggles from the per-user settings
// section of the profile page. Form is data-async so the response
// re-renders the section in place; web.RedirectWithSuccess routes
// the async-loader back to X-Return-Url with the standard
// status=success query param attached.
func (s *Handler) updateSettings(c *gin.Context) {
	u := auth.GetUserFromContext(c)
	us := &models.UserSettings{
		UserID:    u.ID,
		ShowAdult: c.PostForm("show_adult") == "true",
	}
	if err := s.userSettings.Set(c.Request.Context(), us); err != nil {
		web.RedirectWithError(c, err)
		return
	}
	web.RedirectWithSuccess(c)
}
