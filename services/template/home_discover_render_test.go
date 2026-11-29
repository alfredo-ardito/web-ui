package template_test

import (
	"bytes"
	"html/template"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/webtor-io/web-ui/services/web"
)

type homeDiscover struct {
	Addons      []string
	Prefs       struct{}
	Passthrough struct {
		HEVC string `json:"hevc"`
	}
}

// homeView is what the home page's view reads from its data: Discover is set
// for a signed-in visitor (handlers/index Data.Discover) and nil otherwise.
type homeView struct {
	Instruction      string
	ContinueWatching []string
	Discover         *homeDiscover
}

func renderHome(t *testing.T, discover *homeDiscover) string {
	t.Helper()
	h := &web.Helper{}
	stub := func(...any) any { return "" }
	funcs := template.FuncMap{
		"t":     func(lang, key string, args ...interface{}) string { return key },
		"json":  h.Json,
		"asset": func(p string) template.HTML { return template.HTML("<script src=\"" + p + "\"></script>") },
		"has": func(d any, name string) bool {
			return reflect.Indirect(reflect.ValueOf(d)).FieldByName(name).IsValid()
		},
		// Parsed, never run by the Discover block.
		"tn": stub, "tp": stub, "langPath": stub, "canonicalURL": stub, "demoMagnet": stub,
		"withContext": func(c any, d any) any { return d },
	}
	tpl, err := template.New("index.html").Funcs(funcs).ParseFiles("../../templates/views/index.html")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// The sections the home view includes are other templates' business: each
	// `template "name"` it calls that it does not define itself gets an empty body.
	src, err := os.ReadFile("../../templates/views/index.html")
	if err != nil {
		t.Fatal(err)
	}
	var stubs strings.Builder
	for _, m := range regexp.MustCompile(`\{\{-? ?template "([^"]+)"`).FindAllStringSubmatch(string(src), -1) {
		if !strings.Contains(string(src), `define "`+m[1]+`"`) {
			stubs.WriteString(`{{ define "` + m[1] + `" }}{{ end }}`)
		}
	}
	if _, err := tpl.Parse(stubs.String()); err != nil {
		t.Fatalf("parse stubs: %v", err)
	}
	var buf bytes.Buffer
	// The real page is a view over web.Context: dot is its Data, $ the context.
	data := (&web.Context{Lang: "en"}).WithData(homeView{Discover: discover})
	if err := tpl.ExecuteTemplate(&buf, "main", data); err != nil {
		t.Fatalf("render: %v", err)
	}
	return buf.String()
}

// The transcoder's HEVC passthrough answer reaches the home page as
// window._passthrough (handlers/discover Page.Passthrough), next to the
// mount point of the Discover app.
func TestHomeCarriesTheDiscoverBootstrap(t *testing.T) {
	d := &homeDiscover{}
	d.Passthrough.HEVC = "unknown"
	out := renderHome(t, d)
	if want := `window._passthrough = {"hevc":"unknown"};`; !strings.Contains(out, want) {
		t.Errorf("the page does not carry %s:\n%s", want, out)
	}
	if !strings.Contains(out, `id="discover-mount"`) {
		t.Errorf("the page has no Discover mount point")
	}
}

// A visitor without Discover (a guest) gets the home page without it.
func TestHomeWithoutDiscoverHasNoMountPoint(t *testing.T) {
	if out := renderHome(t, nil); strings.Contains(out, "discover-mount") {
		t.Errorf("a page without Discover still mounts it")
	}
}
