package resource

import (
	"bytes"
	"html/template"
	"os"
	"reflect"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	ra "github.com/webtor-io/rest-api/services"
	"github.com/webtor-io/web-ui/services/auth"
	"github.com/webtor-io/web-ui/services/i18n"
	w "github.com/webtor-io/web-ui/services/web"
)

var allLangs = []string{"en", "ru", "es", "de", "fr", "pt", "it", "pl", "tr", "nl", "cs", "zh"}

const intentHash = "08ada5a7a6183aae1e09d831df6748d566095a10"

// helperFuncs registers a helper's methods the way template.Manager.WithHelper
// does (serve.go): every exported method under its name with the first letter
// lowered. Real helpers rather than stubs, so a field path or an argument type
// that is wrong fails here and not on the live page.
func helperFuncs(funcs template.FuncMap, helpers ...any) {
	for _, h := range helpers {
		hv := reflect.ValueOf(h)
		ht := hv.Type()
		for i := 0; i < ht.NumMethod(); i++ {
			name := ht.Method(i).Name
			r, size := utf8.DecodeRuneInString(name)
			funcs[string(unicode.ToLower(r))+name[size:]] = hv.Method(i).Interface()
		}
	}
}

func intentFuncs(t *testing.T) template.FuncMap {
	t.Helper()
	locales, err := os.OpenRoot("../../locales")
	if err != nil {
		t.Fatalf("locales: %v", err)
	}
	t.Cleanup(func() { _ = locales.Close() })
	funcs := template.FuncMap{}
	helperFuncs(funcs, &w.Helper{}, i18n.NewHelper(i18n.New(locales.FS())), NewHelper("test-secret"))
	// Beside the point here, and the zero web.Helper has no asset map.
	funcs["asset"] = func(string) template.HTML { return "" }
	funcs["promoOffer"] = func() any { return nil }
	return funcs
}

// stubTemplates defines, as empty, the templates a view calls that are not
// what a test is about. html/template only notices a missing one when it is
// executed, so a stub keeps the test about its subject.
func stubTemplates(t *testing.T, tpl *template.Template, names ...string) {
	t.Helper()
	for _, n := range names {
		if _, err := tpl.Parse(`{{ define "` + n + `" }}{{ end }}`); err != nil {
			t.Fatalf("stub %s: %v", n, err)
		}
	}
}

// resourceTemplates parses the resource view with the partials its header and
// #content render.
func resourceTemplates(t *testing.T) *template.Template {
	t.Helper()
	tpl, err := template.New("get.html").Funcs(intentFuncs(t)).ParseFiles(
		"../../templates/views/resource/get.html",
		"../../templates/partials/file.html",
		"../../templates/partials/list.html",
		"../../templates/partials/button.html",
		"../../templates/partials/stream_button.html",
		"../../templates/partials/icons.html",
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	stubTemplates(t, tpl, "resource/status", "promo", "vault/button", "library/button",
		"user_video_status/movie_button", "user_video_status/series_button", "user_video_status/rate_button",
		"resource/release_subscribe_banner", "get_ads", "vault/pledge-modal", "user_video_status/rate-modal", "get_extra")
	return tpl
}

// intentPage is a resource page as prepareGetData leaves it. multi: a
// two-file torrent (the list, and the video picked as the item); otherwise a
// single-file one (the item only).
func intentPage(_ string, multi bool) *GetData {
	video := ra.ListItem{ID: "item-mp4", Name: "Sintel.mp4", PathStr: "/Sintel/Sintel.mp4", Type: ra.ListTypeFile, Size: 129241752, MediaFormat: ra.Video}
	gd := &GetData{
		Args: &GetArgs{ID: intentHash, Page: 1, PageSize: pageSize},
		Resource: &ExtendedResource{ResourceResponse: &ra.ResourceResponse{
			ID: intentHash, Name: "Sintel", MagnetURI: "magnet:?xt=urn:btih:" + intentHash, MultiFile: multi,
		}},
	}
	if multi {
		subs := ra.ListItem{ID: "item-srt", Name: "Sintel.en.srt", PathStr: "/Sintel/Sintel.en.srt", Type: ra.ListTypeFile, Size: 1652}
		gd.List = &ra.ListResponse{
			ListItem: ra.ListItem{ID: "dir-sintel", Name: "Sintel", PathStr: "/Sintel", Type: ra.ListTypeDirectory, Size: video.Size + subs.Size},
			Items:    []ra.ListItem{video, subs},
			Count:    2,
		}
		gd.Item = &gd.List.Items[0]
	} else {
		gd.Item = &video
	}
	return gd
}

func pageContext(lang string, gd *GetData) *w.Context {
	return &w.Context{Lang: lang, Data: gd, User: &auth.User{}}
}

func execute(t *testing.T, tpl *template.Template, name string, data any) string {
	t.Helper()
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		t.Fatalf("render %s: %v", name, err)
	}
	return buf.String()
}

// A private torrent's .torrent is served to no one (private_torrent_file), so
// its page links to none; whoever may play it reads instead what playing does
// on their tracker account. No link to the profile: there is nothing about
// private trackers there (S26). A public torrent's page is as it was.
func TestPrivateResourceHasNoTorrentLink(t *testing.T) {
	tpl := resourceTemplates(t)
	tr := intentFuncs(t)["t"].(func(string, string) string)
	notice := template.HTMLEscapeString(tr("en", "private.notice.title"))
	page := func(private bool) string {
		gd := intentPage("", true)
		gd.Resource.Private = private
		return execute(t, tpl, "main", pageContext("en", gd))
	}

	priv := page(true)
	if strings.Contains(priv, "download-torrent") {
		t.Error("a private torrent's page links to its .torrent")
	}
	if !strings.Contains(priv, notice) || !strings.Contains(priv, template.HTMLEscapeString(tr("en", "private.notice.body"))) {
		t.Errorf("no notice on a private torrent's page:\n%s", priv)
	}
	if strings.Contains(priv, "/profile#") {
		t.Error("the notice links to a profile section that does not exist")
	}

	pub := page(false)
	if !strings.Contains(pub, `data-umami-event="download-torrent"`) {
		t.Error("a public torrent's page lost its .torrent link")
	}
	if strings.Contains(pub, notice) {
		t.Error("the private notice on a public torrent's page")
	}
}

// The markup assets/src/js/lib/toolIntent.test.js runs against. Committed,
// because `npm test` must not need a Go toolchain; generated, because the
// script presses the page's own download buttons (form.download-dir in #list,
// form.download in #file) and a hand-written copy of those forms would keep
// passing after the real ones changed.
const toolIntentFixtureRegen = `UPDATE_FIXTURES=1 go test ` +
	`-ldflags '-X google.golang.org/protobuf/reflect/protoregistry.conflictPolicy=ignore' ` +
	`./handlers/resource/ -run TestToolIntentFixturesAreCurrent`

// The markup assets/src/js/lib/archiveDialog.test.js runs against. Committed,
// because `npm test` must not need a Go toolchain; generated, because the
// TAR/ZIP forms carry inline handlers a hand-written copy would not keep.
const archiveFixtureRegen = `UPDATE_FIXTURES=1 go test ` +
	`-ldflags '-X google.golang.org/protobuf/reflect/protoregistry.conflictPolicy=ignore' ` +
	`./handlers/resource/ -run TestArchiveDialogFixtureIsCurrent`

func TestArchiveDialogFixtureIsCurrent(t *testing.T) {
	tpl := resourceTemplates(t)
	ctx := pageContext("en", intentPage("", true))
	got := "<!-- Generated by handlers/resource TestArchiveDialogFixtureIsCurrent — do not edit.\n     " + archiveFixtureRegen + " -->\n" +
		`<div id="content" class="scroll-mt-18">` + execute(t, tpl, "resource/content", ctx) + "</div>\n"

	path := "../../assets/src/js/lib/__fixtures__/archive-dialog.html"
	if os.Getenv("UPDATE_FIXTURES") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v — generate it with:\n\n    %s", err, archiveFixtureRegen)
	}
	if string(want) != got {
		t.Errorf("%s is stale. Regenerate it, then run `npm test`:\n\n    %s", path, archiveFixtureRegen)
	}
}
