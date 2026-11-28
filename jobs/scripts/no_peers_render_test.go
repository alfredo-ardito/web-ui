package scripts

import (
	"bytes"
	"html/template"
	"testing"

	"github.com/webtor-io/web-ui/services/api"
)

func renderModal(t *testing.T, tpl *template.Template, lang string, data any) string {
	t.Helper()
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, "main", data); err != nil {
		t.Fatalf("execute lang=%s: %v", lang, err)
	}
	return buf.String()
}

// The own-key card (Р14) speaks of the user's key for a refused tracker and
// a user with a uid: the seeder announces with the record of the user asking.
func TestOwnKeyRefused(t *testing.T) {
	user := &api.Claims{Uid: "76543210fedcba9876543210fedcba9876543210"}
	for _, c := range []struct {
		name   string
		reason string
		cl     *api.Claims
		want   bool
	}{
		{"refused, uid", "refused", user, true},
		{"dead", "dead", user, false},
		{"no uid", "refused", &api.Claims{}, false},
		{"no claims", "refused", nil, false},
	} {
		if got := ownKeyRefused(c.reason, c.cl); got != c.want {
			t.Errorf("%s: ownKeyRefused = %v, want %v", c.name, got, c.want)
		}
	}
}
