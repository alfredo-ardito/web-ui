package link_resolver

import (
	"context"

	"github.com/pkg/errors"
	log "github.com/sirupsen/logrus"
	cs "github.com/webtor-io/common-services"
	"github.com/webtor-io/web-ui/helpers"
	"github.com/webtor-io/web-ui/models"
	vmodels "github.com/webtor-io/web-ui/models/vault"
	"github.com/webtor-io/web-ui/services/api"
	ci "github.com/webtor-io/web-ui/services/cache_index"
	"github.com/webtor-io/web-ui/services/link_resolver/backends"
	co "github.com/webtor-io/web-ui/services/link_resolver/common"
)

// LinkResolver turns an infohash and file index into a link this instance
// can stream from, and says whether that file is already in hot storage.
type LinkResolver struct {
	pg         *cs.PG
	api        *api.Api
	cacheIndex *ci.CacheIndex
	backend    *backends.Webtor
}

// New creates a LinkResolver backed by Webtor's own streaming.
func New(pg *cs.PG, apiService *api.Api, cacheIndex *ci.CacheIndex) *LinkResolver {
	return &LinkResolver{
		pg:         pg,
		api:        apiService,
		cacheIndex: cacheIndex,
		backend:    backends.NewWebtor(apiService),
	}
}

// ResolveLink resolves a streaming link for the file at (hash, fileIdx).
// fileIdx is passed through as a numeric content_id to rest-api, so no path
// lookup is needed.
func (s *LinkResolver) ResolveLink(ctx context.Context, apiClaims *api.Claims, hash string, fileIdx int) (*co.LinkResult, error) {
	log.WithFields(log.Fields{
		"hash":     hash,
		"file_idx": fileIdx,
	}).Debug("resolving link")
	// rest-api decides first whether this user may play the torrent: a
	// private or banned one must not be served by its hash. Its refusal or
	// failure is the answer.
	if _, err := s.api.GetResourceCached(ctx, apiClaims, hash); err != nil {
		return nil, errors.Wrap(err, "failed to look up resource")
	}
	url, cached, err := s.backend.ResolveLink(ctx, apiClaims, hash, fileIdx)
	if err != nil {
		return nil, errors.Wrap(err, "failed to generate webtor link")
	}
	if cached {
		if merr := s.cacheIndex.MarkAsCached(ctx, models.StreamingBackendTypeWebtor, hash, fileIdx); merr != nil {
			return nil, errors.Wrap(merr, "failed to mark as cached in cache index")
		}
	}
	log.WithFields(log.Fields{
		"url":    helpers.RedactURL(url),
		"cached": cached,
	}).Info("generated webtor link")
	return &co.LinkResult{
		URL:         url,
		ServiceType: models.StreamingBackendTypeWebtor,
		Cached:      cached,
	}, nil
}

// CheckAvailability reports whether the file (hash, fileIdx) is already in
// Webtor's hot storage. fileIdx is always known at the call site (Stremio
// addons and Library streams both populate StreamItem.FileIdx).
func (s *LinkResolver) CheckAvailability(ctx context.Context, hash string, fileIdx int) (*co.CheckAvailabilityResult, error) {
	r, err := s.cacheIndex.IsCached(ctx, hash, fileIdx)
	if err != nil {
		return nil, err
	}
	cached := false
	for _, cir := range r {
		if cir.BackendType == models.StreamingBackendTypeWebtor {
			cached = true
			break
		}
	}
	// Fallback: a resource that is vaulted (vault.resource.vaulted=true) is
	// guaranteed to be in Webtor's hot storage. The cacheIndex only learns
	// about this after a play has gone through ResolveLink, so a freshly
	// vaulted file would otherwise miss the ⚡ marker until first stream.
	// One indexed row read on vault.resource closes that gap cheaply.
	if !cached {
		if db := s.pg.Get(); db != nil {
			res, verr := vmodels.GetResource(ctx, db, hash)
			if verr != nil {
				log.WithError(verr).WithField("hash", hash).Debug("vault resource lookup failed")
			} else if res != nil && res.Vaulted {
				cached = true
				if merr := s.cacheIndex.MarkAsCached(ctx, models.StreamingBackendTypeWebtor, hash, fileIdx); merr != nil {
					log.WithError(merr).WithField("hash", hash).Debug("failed to mark vaulted resource as cached")
				}
			}
		}
	}
	return &co.CheckAvailabilityResult{
		Cached:      cached,
		ServiceType: models.StreamingBackendTypeWebtor,
	}, nil
}
