package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestFrameAncestors(t *testing.T) {
	if FrameAncestors("") != nil {
		t.Fatal("empty sources must not install the middleware")
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(FrameAncestors("'self'"))
	for _, p := range []string{"/", "/ext/magnet", "/:resource_id"} {
		r.GET(p, func(c *gin.Context) { c.String(http.StatusOK, "ok") })
	}
	for _, path := range []string{"/", "/ext/magnet?url=x", "/0123456789abcdef0123456789abcdef01234567", "/a/b/c"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if got := w.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'self'" {
			t.Errorf("%s: Content-Security-Policy = %q", path, got)
		}
	}
}
