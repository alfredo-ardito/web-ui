package notification

import (
	"os"
	"strings"
	"testing"


	vaultModels "github.com/webtor-io/web-ui/models/vault"
	"github.com/webtor-io/web-ui/services/i18n"
)

// TestVaultTemplatesRenderLocalized drives every vault letter through the
// real templates and the real Russian locale -- the pair of things
// TestSubscriptionTemplatesRender deliberately does not cover (it pins the
// no-bundle fallback instead). One Russian word per template is enough: it
// proves the body went through the bundle, without turning the test into a
// second copy of ru.json.
func TestVaultTemplatesRenderLocalized(t *testing.T) {
	locales, err := os.OpenRoot("../../locales")
	if err != nil {
		t.Fatalf("locales: %v", err)
	}
	defer locales.Close()
	s := &Service{
		templateDir: "../../templates/notification",
		domain:      "https://webtor.io",
		i18n:        i18n.New(locales.FS()),
	}
	res := &vaultModels.Resource{ResourceID: "abc123", Name: "My Torrent"}

	for _, tt := range []struct {
		template string
		data     any
		want     []string
	}{
		{"vaulted.html", s.resourceData(res), []string{"сохранён в Vault", "My Torrent", "https://webtor.io/abc123"}},
		{"expired.html", s.resourceData(res), []string{"истёк", "My Torrent"}},
		{"transfer-timeout.html", func() map[string]any {
			d := s.resourceData(res)
			d["Timeout"] = "2 days"
			return d
		}(), []string{"сидеров", "My Torrent", "2 days"}},
		{"expiring.html", map[string]any{
			"Days":      3,
			"Resources": []expiringResource{{Name: "My Torrent", URL: "https://webtor.io/abc123"}},
			"Domain":    "https://webtor.io",
		}, []string{"исчезнут", "My Torrent"}},
	} {
		t.Run(tt.template, func(t *testing.T) {
			body, err := s.render(tt.template, "ru", tt.data)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			for _, w := range tt.want {
				if !strings.Contains(body, w) {
					t.Errorf("body lacks %q:\n%s", w, body)
				}
			}
			if strings.Contains(body, "email.") {
				t.Errorf("body carries a raw message key -- a key is missing from the bundle:\n%s", body)
			}
		})
	}
}
