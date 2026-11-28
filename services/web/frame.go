package web

import "github.com/gin-gonic/gin"

// FrameAncestors limits which sites may frame this instance's pages:
// Content-Security-Policy: frame-ancestors <sources> on every response.
// Empty sources: nil, no header.
func FrameAncestors(sources string) gin.HandlerFunc {
	if sources == "" {
		return nil
	}
	policy := "frame-ancestors " + sources
	return func(c *gin.Context) {
		c.Header("Content-Security-Policy", policy)
		c.Next()
	}
}
