package speedtest

import (
	"context"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	uuid "github.com/satori/go.uuid"
	log "github.com/sirupsen/logrus"
	cs "github.com/webtor-io/common-services"
	"github.com/webtor-io/web-ui/models"
	"github.com/webtor-io/web-ui/services/api"
	"github.com/webtor-io/web-ui/services/template"
	w "github.com/webtor-io/web-ui/services/web"
)

type Handler struct {
	tb   template.Builder[*w.Context]
	sapi *api.Api
	pg   *cs.PG
}

type Data struct {
	TierName  string
	RateLimit uint64
	AutoStart bool
	URLs      []api.SpeedtestURL
}

type QualityTier struct {
	Name     string
	MinSpeed float64
	Ok       bool
}

type ResultData struct {
	SpeedMbps    float64
	SpeedDisplay string
	TierName     string
	RateLimit    uint64
	Quality      []QualityTier
	RateLimited  bool
	ShareURL     string
}

var qualityTiers = []struct {
	Name     string
	MinSpeed float64
}{
	{"480p SD", 2.25},
	{"720p HD", 4.5},
	{"1080p Full HD", 9},
	{"1080p High Bitrate", 15},
	{"4K Ultra HD", 37.5},
}

func RegisterHandler(r *gin.Engine, tm *template.Manager[*w.Context], sapi *api.Api, pg *cs.PG) {
	h := &Handler{
		tb:   tm.MustRegisterViews("speedtest/*").WithLayout("main"),
		sapi: sapi,
		pg:   pg,
	}
	r.GET("/speedtest", h.get)
	r.GET("/speedtest/:id", h.getShared)
	r.POST("/speedtest", h.postResult)
}

func (s *Handler) getTierData(ctx *w.Context) (string, uint64) {
	tierName := "free"
	var rateLimit uint64
	if ctx.Claims != nil && ctx.Claims.Context != nil && ctx.Claims.Context.Tier != nil {
		tierName = ctx.Claims.Context.Tier.Name
	}
	if ctx.Claims != nil && ctx.Claims.Claims != nil && ctx.Claims.Claims.Connection != nil && ctx.Claims.Claims.Connection.Rate != nil {
		rateLimit = *ctx.Claims.Claims.Connection.Rate
	}
	return tierName, rateLimit
}

func (s *Handler) get(c *gin.Context) {
	ctx := w.NewContext(c)
	tierName, rateLimit := s.getTierData(ctx)
	var urls []api.SpeedtestURL
	u, err := s.sapi.GetSpeedtestURLs(c.Request.Context(), ctx.ApiClaims)
	if err != nil {
		log.WithError(err).Warn("failed to get speedtest urls")
	} else {
		urls = u
	}
	s.tb.Build("speedtest/index").HTML(http.StatusOK, ctx.WithData(&Data{
		TierName:  tierName,
		RateLimit: rateLimit,
		AutoStart: c.Request.URL.Query().Has("again"),
		URLs:      urls,
	}))
}

func (s *Handler) postResult(c *gin.Context) {
	ctx := w.NewContext(c)
	tierName, rateLimit := s.getTierData(ctx)

	speedStr := c.PostForm("speed")
	speedMbps, _ := strconv.ParseFloat(speedStr, 64)
	speedMbps = math.Round(speedMbps*10) / 10

	// Save results to DB
	sessionID := s.saveResults(c, speedMbps)

	var shareURL string
	if sessionID != "" {
		shareURL = "/speedtest/" + sessionID
	}

	data := s.buildResultData(speedMbps, tierName, rateLimit, shareURL)

	s.tb.Build("speedtest/result").HTML(http.StatusOK, ctx.WithData(data))
}

func stripQueryParams(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func resolveDestIP(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := u.Hostname()
	ips, err := net.LookupHost(host)
	if err != nil || len(ips) == 0 {
		return ""
	}
	return ips[0]
}

type measurement struct {
	speedMbps  float32
	requestURL string
	destType   string
	destIP     string
}

func (s *Handler) saveResults(c *gin.Context, speedMbps float64) string {
	db := s.pg.Get()
	if db == nil {
		return ""
	}

	var measurements []measurement

	if standardURL := c.PostForm("standard-url"); standardURL != "" && speedMbps > 0 {
		if destIP := resolveDestIP(standardURL); destIP != "" {
			measurements = append(measurements, measurement{
				speedMbps:  float32(speedMbps),
				requestURL: stripQueryParams(standardURL),
				destType:   "standard",
				destIP:     destIP,
			})
		}
	}

	if len(measurements) == 0 {
		return ""
	}

	sessionID := uuid.NewV4()

	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	for _, m := range measurements {
		err := models.CreateSpeedtestResult(ctx, db, &models.SpeedtestResult{
			DestIP:     m.destIP,
			SpeedMbps:  m.speedMbps,
			RequestURL: m.requestURL,
			DestType:   m.destType,
			SessionID:  sessionID,
		})
		if err != nil {
			log.WithError(err).Warn("failed to save speedtest result")
			return ""
		}
	}

	return sessionID.String()
}

func (s *Handler) buildResultData(speedMbps float64, tierName string, rateLimit uint64, shareURL string) *ResultData {
	var quality []QualityTier
	for _, t := range qualityTiers {
		quality = append(quality, QualityTier{
			Name:     t.Name,
			MinSpeed: t.MinSpeed,
			Ok:       speedMbps >= t.MinSpeed,
		})
	}

	rateLimited := rateLimit > 0 && speedMbps >= float64(rateLimit)*0.9

	return &ResultData{
		SpeedMbps:    speedMbps,
		SpeedDisplay: strconv.FormatFloat(speedMbps, 'f', 1, 64),
		TierName:     tierName,
		RateLimit:    rateLimit,
		Quality:      quality,
		RateLimited:  rateLimited,
		ShareURL:     shareURL,
	}
}

func (s *Handler) getShared(c *gin.Context) {
	ctx := w.NewContext(c)

	sessionID, err := uuid.FromString(c.Param("id"))
	if err != nil {
		c.String(http.StatusNotFound, "Not found")
		return
	}

	db := s.pg.Get()
	if db == nil {
		c.String(http.StatusInternalServerError, "Database unavailable")
		return
	}

	results, err := models.GetSpeedtestResultsBySessionID(c.Request.Context(), db, sessionID)
	if err != nil || len(results) == 0 {
		c.String(http.StatusNotFound, "Not found")
		return
	}

	// Sessions from before 2026-10-25 may also hold a "premium" row.
	var speedMbps float64
	for _, r := range results {
		if r.DestType == "standard" {
			speedMbps = float64(r.SpeedMbps)
		}
	}

	data := s.buildResultData(speedMbps, "", 0, "/speedtest/"+sessionID.String())

	s.tb.Build("speedtest/result").HTML(http.StatusOK, ctx.WithData(data))
}
