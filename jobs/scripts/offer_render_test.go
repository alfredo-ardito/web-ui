package scripts

import (
	"strings"
	"testing"

)

func assertRender(t *testing.T, name, out string, want, banned []string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("%s: missing %q:\n%s", name, w, out)
		}
	}
	for _, b := range banned {
		if strings.Contains(out, b) {
			t.Errorf("%s: must not contain %q:\n%s", name, b, out)
		}
	}
}

