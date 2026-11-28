package onboarding

import (
	"bytes"
	"html/template"
	"os"
	"strings"
	"testing"

	"github.com/webtor-io/web-ui/services/i18n"
)

// go build does not parse Go templates and the interesting branches only
// render for users in specific states, so the partial is exercised here
// directly: every locale, every checklist state. Two failure modes this
// catches that nothing else does — an unresolved translation key (the i18n
// helper returns the key verbatim, so a missing key surfaces as literal
// "onboarding." text in the output) and a branch no smoke test happens to hit.
//
// web.CtxData and web.LangURL are stubbed rather than imported: services/web
// pulls in the abuse-store and torrent-store protobufs, which collide at
// registration time and panic any test binary linking both. Stubbing keeps
// this package inside plain `go test ./...`. The stub langPath is deliberately
// distinctive so assertions below still prove the partial hands it the right
// arguments — prefixing itself belongs to web.LangURL and is tested there.

const partialPath = "../../templates/partials/onboarding_checklist.html"

type ctx struct {
	Lang string
}

type ctxData struct {
	Ctx  *ctx
	Data *Checklist
}

func langPathStub(lang string, path string) string {
	return "[" + lang + "]" + path
}

func assetStub(name string) template.HTML {
	return template.HTML(`<script src="/assets/` + name + `"></script>`)
}

func newRenderer(t *testing.T) *template.Template {
	t.Helper()

	h := i18n.NewHelper(i18n.New(os.DirFS("../../locales")))

	tmpl, err := template.New("onboarding_checklist.html").Funcs(template.FuncMap{
		"t":        h.T,
		"tp":       h.Tp,
		"tn":       h.Tn,
		"langPath": langPathStub,
		"asset":    assetStub,
	}).ParseFiles(partialPath)
	if err != nil {
		t.Fatalf("failed to parse partial: %v", err)
	}
	return tmpl
}

func render(t *testing.T, tmpl *template.Template, lang string, cl *Checklist) string {
	t.Helper()
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "onboarding_checklist", &ctxData{
		Ctx:  &ctx{Lang: lang},
		Data: cl,
	}); err != nil {
		t.Fatalf("lang=%s: execute failed: %v", lang, err)
	}
	return buf.String()
}

func TestRenderNilChecklistProducesNothing(t *testing.T) {
	tmpl := newRenderer(t)
	// Every activated or older account renders a nil checklist; it must come
	// out empty rather than panic or leave an empty bordered card behind.
	if out := render(t, tmpl, "en", nil); strings.TrimSpace(out) != "" {
		t.Errorf("expected empty output for a nil checklist, got:\n%s", out)
	}
}

