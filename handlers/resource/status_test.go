package resource

import (
	"context"
	"testing"
	"time"

	"github.com/webtor-io/web-ui/services/api"
	"github.com/webtor-io/web-ui/services/statusview"
)

// --- Mock implementations ---

// --- Tests for resolveStatus ---

func TestResolveStatus_Idle(t *testing.T) {
	status := resolveStatus(nil)
	if status.State != "idle" {
		t.Errorf("expected idle, got %q", status.State)
	}
}

func TestResolveStatus_Caching(t *testing.T) {
	stats := &TorrentStatsData{Total: 100, Completed: 45, Seeders: 3}
	status := resolveStatus(stats)
	if status.State != "caching" {
		t.Errorf("expected caching, got %q", status.State)
	}
	if status.Progress != 45 {
		t.Errorf("expected progress 45, got %v", status.Progress)
	}
	if status.Seeders != 3 {
		t.Errorf("expected seeders 3, got %v", status.Seeders)
	}
}

func TestResolveStatus_Cached(t *testing.T) {
	stats := &TorrentStatsData{Total: 100, Completed: 100, Seeders: 5}
	status := resolveStatus(stats)
	if status.State != "cached" {
		t.Errorf("expected cached, got %q", status.State)
	}
}

func TestResolveStatus_StatsZeroTotal(t *testing.T) {
	stats := &TorrentStatsData{Total: 0, Completed: 0, Seeders: 1}
	status := resolveStatus(stats)
	if status.State != "idle" {
		t.Errorf("expected idle for zero total stats, got %q", status.State)
	}
}

// --- Tests for prepareInitialStatus ---

func TestPrepareInitialStatus_Idle(t *testing.T) {
	h := &Handler{}
	status := h.prepareInitialStatus(context.Background(), "test-id")
	if status.State != "idle" {
		t.Errorf("expected idle, got %q", status.State)
	}
}

func TestResolveStatus_CarriesSeedersLeechersPeers(t *testing.T) {
	st := resolveStatus(&TorrentStatsData{Total: 100, Completed: 10, Seeders: 4, Leechers: 9, Peers: 13})
	if st.State != "caching" || st.Seeders != 4 || st.Leechers != 9 || st.Peers != 13 {
		t.Errorf("swarm counters must ride on the status: %+v", st)
	}
}

type testPiece = struct {
	Position int  `json:"position"`
	Complete bool `json:"complete"`
	Priority int  `json:"priority"`
}

func evWith(ps ...testPiece) api.EventData {
	var ev api.EventData
	ev.Pieces = append(ev.Pieces, ps...)
	return ev
}

func TestPieceMap_FullThenDiff(t *testing.T) {
	// A stream opens with the full list: 512 pieces → 256 cells of two.
	var full api.EventData
	for i := 0; i < 512; i++ {
		full.Pieces = append(full.Pieces, testPiece{Position: i, Complete: i < 3})
	}
	var m pieceMap
	m.apply(full)
	fill, active := m.buckets()
	if len(fill) != PieceBuckets || fill[0] != 255 || fill[1] != 127 || fill[2] != 0 {
		t.Fatalf("after full: %v", fill[:4])
	}
	if m.done() != 3 || len(m.complete) != 512 {
		t.Errorf("counts after full: done %d total %d", m.done(), len(m.complete))
	}
	// Then only what changed: piece 3 completes, piece 4 starts fetching.
	m.apply(evWith(testPiece{Position: 3, Complete: true}, testPiece{Position: 4, Priority: 1}))
	fill, active = m.buckets()
	if fill[1] != 255 {
		t.Errorf("diff must patch the map, not replace it: cell 1 = %d", fill[1])
	}
	if fill[0] != 255 {
		t.Errorf("untouched cells must keep their state: cell 0 = %d", fill[0])
	}
	if active[0]&(1<<2) == 0 {
		t.Errorf("fetching piece 4 must light cell 2: %08b", active[0])
	}
	if m.done() != 4 {
		t.Errorf("done after diff: %d", m.done())
	}
	// An event without pieces (peers changed only) leaves the map alone.
	m.apply(api.EventData{Peers: 9})
	if f, _ := m.buckets(); f[1] != 255 || len(f) != PieceBuckets {
		t.Error("a pieceless event must not erase the map")
	}
}

func TestPieceMap_SmallTorrentAndDiffOnlyStream(t *testing.T) {
	var m pieceMap
	var small api.EventData
	for i := 0; i < 10; i++ {
		small.Pieces = append(small.Pieces, testPiece{Position: i, Complete: i%2 == 0})
	}
	m.apply(small)
	fill, _ := m.buckets()
	if len(fill) != 10 || fill[0] != 255 || fill[1] != 0 {
		t.Errorf("small torrent, one cell per piece: %v", fill)
	}
	// A stream that (for whatever reason) never sent the full list still
	// yields a picture sized by the highest position seen.
	var d pieceMap
	d.apply(evWith(testPiece{Position: 7, Complete: true}))
	if len(d.complete) != 8 || d.done() != 1 {
		t.Errorf("diff-only sizing: %d/%d", d.done(), len(d.complete))
	}
	var empty pieceMap
	if f, _ := empty.buckets(); f != nil {
		t.Error("nothing known → no bar")
	}
}

// Complete content draws no bar — the badge already says it; the bar exists
// only while something moves.
// presented is st as the stream sends it: presented for the resource page
// (withView) or for a Vault dashboard row.
func presented(st *TorrentStatus, withView bool) *TorrentStatus {
	env := &viewEnv{lang: "en", loc: ruLoc().Localizer("en"), tier: "free", withView: withView}
	env.present(st, statusview.Viewer{}, statusview.Viewer{}, 0, 0, dashT0)
	return st
}

// The verdict is earned, not assumed: nothing is said about partially cached
// content for the first settleAfter unless activity proves it alive; after
// that it is paused — nothing moves — and only a swarm that stayed empty for
// the whole long window is called dead.
func TestJudgeSwarm(t *testing.T) {
	cases := []struct {
		name     string
		observed time.Duration
		activity bool
		seeders  int
		peers    int
		want     swarmVerdict
	}{
		{"fresh stream, quiet, seeders around", time.Second, false, 3, 5, verdictChecking},
		{"fresh stream, quiet, empty swarm", time.Second, false, 0, 0, verdictChecking},
		{"fresh stream but bytes moving", time.Second, true, 0, 0, verdictCaching},
		{"settled, quiet, seeders around → paused", 6 * time.Second, false, 2, 4, verdictPaused},
		{"settled, quiet, only peers → paused", 6 * time.Second, false, 0, 4, verdictPaused},
		// A cold seeder pod sees nobody for tens of seconds while it reaches
		// trackers and the DHT — paused (nothing moves), not "no seeders",
		// and not a spinner: checking ends at settleAfter whoever is around.
		{"6 s, quiet, nobody → paused", 6 * time.Second, false, 0, 0, verdictPaused},
		{"29 s, quiet, nobody → still paused", 29 * time.Second, false, 0, 0, verdictPaused},
		{"31 s, quiet, nobody → no seeders", 31 * time.Second, false, 0, 0, verdictNoSeeders},
		{"31 s, quiet, a peer showed up → paused", 31 * time.Second, false, 0, 1, verdictPaused},
		{"settled and moving → caching", 60 * time.Second, true, 1, 1, verdictCaching},
	}
	for _, c := range cases {
		if got := judgeSwarm("caching", c.observed, c.observed, c.activity, true, c.seeders, c.peers); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if judgeSwarm("vaulting", time.Minute, time.Minute, false, true, 0, 0) != verdictCaching || judgeSwarm("idle", time.Minute, time.Minute, false, true, 0, 0) != verdictCaching {
		t.Error("only caching is judged")
	}
	// Cold replies: the seeder did not join the swarm, so an empty swarm
	// is not evidence — paused at once, never "checking", never "no seeders".
	for _, d := range []time.Duration{time.Second, 6 * time.Second, 31 * time.Second} {
		if got := judgeSwarm("caching", d, 0, false, false, 0, 0); got != verdictPaused {
			t.Errorf("cold, quiet, %v: got %v, want paused", d, got)
		}
	}
	// A reconnect: watched for a minute, the new stream's swarm live for
	// five seconds -- settled (no spinner again), not yet "no seeders".
	if got := judgeSwarm("caching", time.Minute, 5*time.Second, false, true, 0, 0); got != verdictPaused {
		t.Errorf("reconnected, empty for 5 s: got %v, want paused", got)
	}
	if judgeSwarm("caching", time.Second, 0, true, false, 0, 0) != verdictCaching {
		t.Error("cold but moving must still read as caching")
	}
	if hasActive([]byte{0, 0}) || !hasActive([]byte{0, 4}) {
		t.Error("hasActive bitset check")
	}
}

func TestReconnectPolicy(t *testing.T) {
	inProgress := &TorrentStatsData{Total: 100, Completed: 40}
	fresh := 3 * time.Second
	if !shouldReconnect(inProgress, 0, fresh) || !shouldReconnect(inProgress, 4, fresh) {
		t.Error("a download interrupted mid-flight is worth reconnecting for")
	}
	if shouldReconnect(inProgress, 5, fresh) {
		t.Error("retries are bounded")
	}
	// The seeder unloads idle torrents itself: a stream that closes after a
	// quiet spell, or with no progress ever seen, must not wake a pod.
	if shouldReconnect(inProgress, 0, 2*time.Minute) || shouldReconnect(inProgress, 0, -1) {
		t.Error("no recent activity: let it go idle instead of waking a seeder")
	}
	if shouldReconnect(&TorrentStatsData{Total: 100, Completed: 0}, 0, fresh) {
		t.Error("nothing stored yet: do not wake a seeder for it")
	}
	if shouldReconnect(&TorrentStatsData{Total: 100, Completed: 100}, 0, fresh) || shouldReconnect(nil, 0, fresh) {
		t.Error("complete or unknown: nothing to reconnect for")
	}
	if sinceProgress(time.Time{}, time.Now()) != -1 {
		t.Error("no progress observed reads as -1")
	}
}
