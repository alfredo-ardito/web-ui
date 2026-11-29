package resource

import (
	"context"
	"html/template"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/webtor-io/web-ui/services/i18n"
	"github.com/webtor-io/web-ui/services/statusview"
)

func ruLoc() *i18n.Service { return i18n.New(os.DirFS("../../locales")) }

var dashT0 = time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)

// badgeTemplates parses the badge partial alone: the one element every page
// draws a status pill with.
func badgeTemplates(t *testing.T) *template.Template {
	t.Helper()
	tpl, err := template.New("badge.html").ParseFiles("../../templates/partials/status/badge.html")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return tpl
}

// The Vault page's own pills (a pledge "Saved", "Expiring", the row's badge
// before its first message) are the same element in one of its tones; the
// helper the template makes them with places them without an id -- a row
// each, an id would repeat.
func TestStatusBadgeHelper(t *testing.T) {
	got := NewHelper("s").StatusBadge("vault", "vault", "Сохранён")
	want := statusview.BadgeEl{Badge: statusview.Badge{Tone: "vault", Icon: "vault", Label: "Сохранён"}}
	if got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
	html := txRender(t, badgeTemplates(t), "status/badge", got)
	if strings.Contains(html, " id=") || !strings.Contains(html, `data-tx-badge tabindex="-1" data-tone="vault" data-icon="vault"`) ||
		!strings.Contains(html, `<use href="#tx-b-vault">`) || !strings.Contains(html, `<span class="badge-text" title="Сохранён"><span data-tx-blabel>Сохранён</span>`) {
		t.Errorf("rendered:\n%s", html)
	}
	// The resource page's badge describes its chain.
	html = txRender(t, badgeTemplates(t), "status/badge", statusview.Badge{Tone: "cyan", Icon: "dots", Label: "x"}.El("tx-bdesc"))
	if !strings.Contains(html, `<span class="badge-text" id="tx-bdesc" title="x"><span data-tx-blabel>x</span>`) {
		t.Errorf("described:\n%s", html)
	}
}

// The words never wrap, and a phone's Vault column cuts most states ("Ждём
// сидо…"): the words carry their whole text -- label and swarm, as they
// read -- as a title, the one way left to read a cut badge with a mouse.
func TestStatusBadgeTitleIsItsWholeText(t *testing.T) {
	tpl := badgeTemplates(t)
	for _, c := range []struct {
		b     statusview.Badge
		title string
	}{
		{statusview.Badge{Tone: "vault", Icon: "up", Pulse: true, Label: "Сохраняется 64%", Extra: "(9 сидов)"}, "Сохраняется 64% (9 сидов)"},
		{statusview.Badge{Tone: "vault", Icon: "clock", Label: "Ждём сидов"}, "Ждём сидов"},
		{statusview.Badge{Tone: "warn", Icon: "warn", Label: `a "b" & <c>`}, `a &#34;b&#34; &amp; &lt;c&gt;`},
	} {
		html := txRender(t, tpl, "status/badge", c.b.El(""))
		if !strings.Contains(html, `<span class="badge-text" title="`+c.title+`">`) {
			t.Errorf("%+v:\n%s", c.b, html)
		}
	}
}

// The dev preview (debugStatus) is inert under GIN_MODE=release: /vault
// forwards debug_status and the rest from any page URL to every live row's
// stream (lib/statusDebug.js, no client-side gate), so the server's check
// is all that keeps a production stream from saying what its URL asks. The
// same request in test mode is the preview -- the query is not what fails.
func TestStatusStream_DebugPreviewIsInertInRelease(t *testing.T) {
	node := newFakeNode(t, atCapEvents(3))
	h := &Handler{api: testAPI(t, node.srv)}
	srv := statusServer(t, h, "free", "5M")
	prev := gin.Mode()
	t.Cleanup(func() { gin.SetMode(prev) })
	first := func(q string) map[string]any {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		msgs, _, _ := sseStream(ctx, t, srv.URL+"/"+ssHash+"/status?_csrf=tok&"+q)
		return until(t, msgs, 5*time.Second, "the first status", func(map[string]any) bool { return true })
	}
	const q = "debug_status=vaulted"
	gin.SetMode(gin.TestMode)
	if m := first(q); m["state"] != "vaulted" {
		t.Fatalf("test mode: the preview not taken: %v", m)
	}
	gin.SetMode(gin.ReleaseMode)
	if m := first(q); m["state"] != "cached" || get(m, "badge", "label") != "Cached" {
		t.Errorf("release: %v, want the torrent's own status (cached)", m)
	}
}
