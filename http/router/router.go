package router

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/controller/web"
	"net/http"
	"os"
)

func WebInit(g *gin.Engine) {
	// The admin UI normally runs in its own container (rustdesk-api-web) that
	// serves /_admin itself. Serve it here only when a bundled build exists
	// (release archives, .deb, all-in-one images).
	st, err := os.Stat(global.Config.Gin.ResourcesPath + "/admin")
	adminBundled := err == nil && st.IsDir()
	i := &web.Index{AdminBundled: adminBundled}
	g.GET("/", i.Index)

	if global.Config.App.WebClient == 1 {
		g.GET("/webclient-config/index.js", i.ConfigJs)
	}

	if global.Config.App.WebClient == 1 {
		g.StaticFS("/webclient", http.Dir(global.Config.Gin.ResourcesPath+"/web"))
	}
	if adminBundled {
		g.StaticFS("/_admin", http.Dir(global.Config.Gin.ResourcesPath+"/admin"))
	}
}
