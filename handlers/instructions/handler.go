package instructions

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/urfave/cli"
	"github.com/webtor-io/web-ui/services/template"
	"github.com/webtor-io/web-ui/services/web"
)

type Handler struct {
	tb template.Builder[*web.Context]
}

func RegisterHandler(c *cli.Context, r *gin.Engine, tm *template.Manager[*web.Context]) {
	h := &Handler{
		tb: tm.MustRegisterViews("instructions/**/*").WithLayout("main"),
	}

	r.GET("/instructions/*template", h.get)
}

func (s *Handler) get(c *gin.Context) {
	s.tb.Build("instructions"+c.Param("template")).HTML(http.StatusOK, web.NewContext(c).WithData(&struct{}{}))
}
