package models

import (
	"context"

	"github.com/go-pg/pg/v10"
	"github.com/pkg/errors"
)

// PurgeResourceByID wipes every web-ui trace of a banned/stoplist
// infohash in a single transaction. FK cascades handle the heavy
// lifting: `media_info → movie/series → episode → resource_metadata`
// is `ON DELETE CASCADE`, so a single `DELETE FROM media_info` clears
// the whole media stack. Tables that point to `user(user_id)` instead
// of the resource (library, watch_history, cache_index, user_subtitle,
// torrent_resource, ai_enrich.query) need explicit deletes.
//
// Two consumers today:
//   - handlers/event/banned.go on the NATS `resource.banned` broadcast
//     from abuse-store (live ban path)
//   - services/enrich on stoplist rejections seen during the
//     metadata-only backfill (cleanup of pre-existing leakage that
//     pre-dates abuse-store wiring)
//
// Idempotent: re-running on a hash whose rows are already gone is a
// no-op. Caller logs success / failure — this function only returns
// the error.
func PurgeResourceByID(ctx context.Context, db *pg.DB, infohash string) error {
	if infohash == "" {
		return errors.New("infohash is empty")
	}
	return db.RunInTransaction(ctx, func(tx *pg.Tx) error {
		// media_info cascades to movie, series (→ episode), episode,
		// resource_metadata.
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_info WHERE resource_id = ?`, infohash); err != nil {
			return errors.Wrap(err, "failed to delete media_info row")
		}

		// Per-user / cache rows that have no FK on the resource.
		// ai_enrich.query: diagnostic resource_id column (non-unique,
		// PK is (parsed_title, parsed_year, content_type)) records the
		// first torrent that triggered the memoized Claude lookup —
		// best-effort cleanup of the diagnostic trace.
		// thumbnail has no FK on media_info, so unlike movie/series/episode/
		// resource_metadata it does NOT go by cascade above — it has to be
		// deleted explicitly. It matters more than the other rows here: the
		// thumbnail is a frame extracted out of the video itself, and it is
		// served by the public, unauthenticated /lib/poster/ route. The S3
		// blob and the derived render cache outlive this DELETE (their keys
		// carry no resource_id), which is why poster_resolver.Resolve also
		// refuses to consult a thumbnail once media_info is gone — the
		// serving path is the guard, this is the cleanup.
		//
		// release_subscription_hit keeps producing magnet rows in
		// subscription mail for a banned release until its row goes too.
		for _, q := range []string{
			`DELETE FROM library WHERE resource_id = ?`,
			`DELETE FROM watch_history WHERE resource_id = ?`,
			`DELETE FROM cache_index WHERE resource_id = ?`,
			`DELETE FROM torrent_resource WHERE resource_id = ?`,
			`DELETE FROM user_subtitle WHERE resource_id = ?`,
			`DELETE FROM ai_enrich.query WHERE resource_id = ?`,
			`DELETE FROM thumbnail WHERE resource_id = ?`,
			`DELETE FROM release_subscription_hit WHERE infohash = ?`,
		} {
			if _, err := tx.ExecContext(ctx, q, infohash); err != nil {
				return errors.Wrapf(err, "failed to execute cleanup query: %s", q)
			}
		}
		return nil
	})
}
