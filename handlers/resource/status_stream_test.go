package resource

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/urfave/cli"
	cp "github.com/webtor-io/claims-provider/proto"
	ra "github.com/webtor-io/rest-api/services"

	"github.com/webtor-io/web-ui/services/api"
	uclaims "github.com/webtor-io/web-ui/services/claims"
	"github.com/webtor-io/web-ui/services/i18n"
	vault "github.com/webtor-io/web-ui/services/vault"

	vaultModels "github.com/webtor-io/web-ui/models/vault"
)

// The status stream end to end: the real status handler and statusLoop
// against one fake that is both rest-api (the list and the export the loop
// asks for) and thp (the export's download URL points back at it, so the
// derived /session-stats URL does too). The helpers have their own tests;
// this is the wiring between them — that the session stream is opened only
// when asked for, with a token minted here and never sent on, and that the
// view on the SSE message follows it.

// fakeNode is rest-api and the torrent's thp in one server.
type fakeNode struct {
	srv *httptest.Server
	// events are written to a /session-stats stream in order, then the
	// stream stays open and silent until the client goes.
	events   []string
	sessions atomic.Int32
	mu       sync.Mutex
	sessURL  string
	// sessStatus answers /session-stats with this status and no stream.
	sessStatus int
	// pace: after events, one more at-cap event every pace until the
	// token's expiry, where the stream ends -- as thp's does. Zero: silent
	// until the client goes.
	pace time.Duration
	// openDelay: every /session-stats answers this late (a slow node).
	openDelay time.Duration
	// stats: the seeder's stats stream -- when set, the export carries a
	// torrent_client_stat item (the content is not cached) and its URL
	// serves these frames at their times, then stays open and silent --
	// or, with statsEnd, ends (the seeder closes it once the torrent is
	// complete); statsEndedAt is when.
	stats        []statFrame
	statsEnd     bool
	statsEndedAt time.Time
	// statsNext: what every stats stream after the first serves instead
	// of stats (a reconnect lands on a new pod); nil -- the same frames.
	// statOpens counts the stats streams opened.
	statsNext []statFrame
	statOpens atomic.Int32
	// sessFrames: the /session-stats stream writes these at their times
	// from its open (after events), then stays open and silent;
	// sessWritten is when each went out.
	sessFrames  []statFrame
	sessWritten []time.Time
}

// statFrame is one statupdate frame of the seeder's stats stream, written
// at its time from the stream's open.
type statFrame struct {
	at   time.Duration
	data string
}

func newFakeNode(t *testing.T, events []string, opts ...func(*fakeNode)) *fakeNode {
	t.Helper()
	n := &fakeNode{events: events}
	for _, o := range opts {
		o(n)
	}
	n.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/resource/"+ssHash+"/list":
			_ = json.NewEncoder(w).Encode(ra.ListResponse{ListItem: ra.ListItem{ID: "root", Size: 1 << 30}})
		case r.URL.Path == "/resource/"+ssHash+"/export/root":
			// Cached content: no torrent_client_stat, the download item
			// stands in for the node's host.
			items := map[string]ra.ExportItem{
				"download": {URL: n.srv.URL + "/" + ssHash + "/Movie.mkv?api-key=K&download=true&token=EXPORT-TOKEN"},
			}
			if n.stats != nil {
				items["torrent_client_stat"] = ra.ExportItem{URL: n.srv.URL + "/" + ssHash + "/stat?stats=true"}
			}
			_ = json.NewEncoder(w).Encode(ra.ExportResponse{ExportItems: items})
		case r.URL.Path == "/"+ssHash+"/stat" && n.stats != nil:
			w.Header().Set("Content-Type", "text/event-stream")
			frames := n.stats
			if n.statOpens.Add(1) > 1 && n.statsNext != nil {
				frames = n.statsNext
			}
			start := time.Now()
			for _, f := range frames {
				select {
				case <-time.After(time.Until(start.Add(f.at))):
				case <-r.Context().Done():
					return
				}
				_, _ = fmt.Fprintf(w, "event: statupdate\ndata: %s\n\n", f.data)
				w.(http.Flusher).Flush()
			}
			if n.statsEnd {
				n.mu.Lock()
				n.statsEndedAt = time.Now()
				n.mu.Unlock()
				return
			}
			<-r.Context().Done()
		case r.URL.Path == "/session-stats/"+ssHash:
			n.sessions.Add(1)
			n.mu.Lock()
			n.sessURL = r.URL.String()
			n.mu.Unlock()
			if n.sessStatus != 0 {
				w.WriteHeader(n.sessStatus)
				return
			}
			if n.openDelay > 0 {
				select {
				case <-time.After(n.openDelay):
				case <-r.Context().Done():
					return
				}
			}
			w.Header().Set("Content-Type", "text/event-stream")
			for _, e := range n.events {
				_, _ = fmt.Fprintf(w, "data: %s\n\n", e)
				w.(http.Flusher).Flush()
			}
			start := time.Now()
			for _, f := range n.sessFrames {
				select {
				case <-time.After(time.Until(start.Add(f.at))):
				case <-r.Context().Done():
					return
				}
				_, _ = fmt.Fprintf(w, "data: %s\n\n", f.data)
				w.(http.Flusher).Flush()
				n.mu.Lock()
				n.sessWritten = append(n.sessWritten, time.Now())
				n.mu.Unlock()
			}
			if n.pace == 0 {
				<-r.Context().Done()
				return
			}
			tok, _, err := jwt.NewParser().ParseUnverified(r.URL.Query().Get("token"), jwt.MapClaims{})
			if err != nil {
				t.Errorf("session-stats token: %v", err)
				return
			}
			exp, _ := tok.Claims.GetExpirationTime()
			end := time.NewTimer(time.Until(exp.Time))
			defer end.Stop()
			tick := time.NewTicker(n.pace)
			defer tick.Stop()
			for {
				select {
				case <-r.Context().Done():
					return
				case <-end.C:
					return
				case <-tick.C:
					_, _ = fmt.Fprintf(w, "data: %s\n\n", atCapEvent)
					w.(http.Flusher).Flush()
				}
			}
		default:
			t.Errorf("unexpected upstream call %s", r.URL.Path)
			w.WriteHeader(http.StatusTeapot)
		}
	}))
	t.Cleanup(n.srv.Close)
	return n
}

func (n *fakeNode) sessionURL() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.sessURL
}

// sessFrameAt is when the i-th of sessFrames went out; zero before it did.
func (n *fakeNode) sessFrameAt(i int) time.Time {
	n.mu.Lock()
	defer n.mu.Unlock()
	if i < len(n.sessWritten) {
		return n.sessWritten[i]
	}
	return time.Time{}
}

func (n *fakeNode) statsEnded() time.Time {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.statsEndedAt
}

// testAPI points an api.Api at the fake with every flag explicit: the flags
// read their env vars on Apply, and a developer shell with RAPIDAPI_HOST set
// would otherwise send these requests to the real API.
func testAPI(t *testing.T, upstream *httptest.Server) *api.Api {
	t.Helper()
	u, _ := url.Parse(upstream.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	for _, f := range api.RegisterFlags(nil) {
		f.Apply(fs)
	}
	if err := fs.Parse([]string{
		"--webtor-rest-api-host", host,
		"--webtor-rest-api-port", port,
		"--webtor-rest-api-secure=false",
		"--webtor-secret", testSecret,
		"--rapidapi-host", "",
		"--rapidapi-key", "",
	}); err != nil {
		t.Fatal(err)
	}
	return api.New(cli.NewContext(cli.NewApp(), fs, nil), upstream.Client())
}

// statusServer serves the real status handler the way the app does, minus
// the page: a session and a CSRF token in place, the viewer's tier in the
// claims, language routing.
func statusServer(t *testing.T, h *Handler, tier, rate string, mw ...gin.HandlerFunc) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(mw...)
	r.Use(sessions.Sessions("session", cookie.NewStore([]byte("test-secret"))))
	r.Use(func(c *gin.Context) {
		c.Set("csrfSecret", "s")
		c.Set("csrfToken", "tok")
		ctx := context.WithValue(c.Request.Context(), api.ClaimsContext{}, &api.Claims{SessionID: "s1", Domain: "webtor.example", Rate: rate, Role: tier})
		ctx = context.WithValue(ctx, uclaims.Context{}, &cp.GetResponse{Context: &cp.Context{Tier: &cp.Tier{Name: tier}}})
		c.Request = c.Request.WithContext(ctx)
	})
	r.Use(i18n.GinMiddleware(i18n.New(os.DirFS("../../locales"))))
	r.GET("/:resource_id/status", h.status)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

// sseStream reads a status stream: "message" events on msgs, and every raw
// line on raw (to check what never goes out). msgs closes when the server
// ends the stream.
func sseStream(ctx context.Context, t *testing.T, u string) (msgs <-chan map[string]any, raw *strings.Builder, rawMu *sync.Mutex) {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	out := make(chan map[string]any, 64)
	raw, rawMu = &strings.Builder{}, &sync.Mutex{}
	go func() {
		defer close(out)
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		ev := ""
		for sc.Scan() {
			line := sc.Text()
			rawMu.Lock()
			raw.WriteString(line + "\n")
			rawMu.Unlock()
			if strings.HasPrefix(line, "event:") {
				ev = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
				continue
			}
			if ev == "message" && strings.HasPrefix(line, "data:") {
				var m map[string]any
				if json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &m) == nil {
					out <- m
				}
			}
		}
	}()
	return out, raw, rawMu
}

// until reads messages until one satisfies ok, or fails after d.
func until(t *testing.T, msgs <-chan map[string]any, d time.Duration, what string, ok func(map[string]any) bool) map[string]any {
	t.Helper()
	deadline := time.After(d)
	for {
		select {
		case m, open := <-msgs:
			if !open {
				t.Fatalf("stream ended before %s", what)
			}
			if ok(m) {
				return m
			}
		case <-deadline:
			t.Fatalf("no message with %s within %v", what, d)
		}
	}
}

// get walks a decoded JSON value: get(m, "view", "segs", 1, "tone").
func get(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			a, _ := v.([]any)
			if k >= len(a) {
				return nil
			}
			v = a[k]
		}
	}
	return v
}

// atCapEvent is thp's event for a session held at a 5M cap.
const atCapEvent = `{"window_sec":5,"bytes_per_sec":655360,"conns":1,"rate":"5M","throttled":0.8}`

// atCapEvents are thp's events for a session held at a 5M cap; the first
// one, like thp's own, covers a zero-length window, the next four a window
// thp's ring is still filling (nothing of the plan turns on over those:
// statusview.PlanBoxFromOpen of them reach the box).
func atCapEvents(n int) []string {
	out := []string{`{"window_sec":5,"bytes_per_sec":0,"conns":1,"rate":"5M"}`}
	for i := 0; i < n; i++ {
		out = append(out, atCapEvent)
	}
	return out
}

// fakeStatusVault is Vault's word on the torrent for the status loop; calls
// counts the database reads.
type fakeStatusVault struct {
	res   *vaultModels.Resource
	calls *atomic.Int32
}

func (v fakeStatusVault) GetResource(context.Context, string) (*vaultModels.Resource, error) {
	if v.calls != nil {
		v.calls.Add(1)
	}
	return v.res, nil
}

func (v fakeStatusVault) GetVaultAPIResource(context.Context, string) (*vault.Resource, error) {
	return nil, nil
}

// blockingVault is a database that never answers: every read waits for
// its context.
type blockingVault struct{ calls *atomic.Int32 }

func (v blockingVault) GetResource(ctx context.Context, _ string) (*vaultModels.Resource, error) {
	v.calls.Add(1)
	<-ctx.Done()
	return nil, ctx.Err()
}

func (v blockingVault) GetVaultAPIResource(ctx context.Context, _ string) (*vault.Resource, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// slowDBVault is an exhausted pool in front of a Vault API that answers:
// the database read waits for its context, the API's call answers at once
// -- unless its context is over already.
type slowDBVault struct{ api *vault.Resource }

func (v slowDBVault) GetResource(ctx context.Context, _ string) (*vaultModels.Resource, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (v slowDBVault) GetVaultAPIResource(ctx context.Context, _ string) (*vault.Resource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return v.api, nil
}

// The database spends the read's whole budget, and the API's call after it
// fails at once: a transfer under way keeps the progress the last read
// had, as it keeps the row. It read "Saving 0%" -- the /vault row's fill
// reset -- for as long as the pool stayed exhausted (11 950 pool timeouts
// in six hours on 2026-09-27).
func TestReadVault_SlowDatabaseKeepsTheTransfer(t *testing.T) {
	t.Parallel()
	at64 := &vault.Resource{Status: vault.StatusProcessing, StoredSize: 64, TotalSize: 100}
	h := &Handler{statusVault: slowDBVault{at64}}
	db, res := h.readVault(context.Background(), "res", &vaultModels.Resource{Funded: true}, at64)
	if st := resolveVaultState(db, res); st.State != "vaulting" || st.Progress != 64 {
		t.Errorf("the database did not answer: %s %v%%, want vaulting 64%%", st.State, st.Progress)
	}
}

