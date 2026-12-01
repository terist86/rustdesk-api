package web

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
)

type Index struct {
	// AdminBundled: the API serves /_admin itself (resources/admin exists).
	AdminBundled bool
}

// Index sends the browser to the bundled admin UI. Without a bundled UI the
// API cannot know whether anything in front of it serves /_admin, so it
// answers itself; the rustdesk-api-web container redirects / to /_admin/ on
// its own.
func (i *Index) Index(c *gin.Context) {
	if i.AdminBundled {
		c.Redirect(302, "/_admin/")
		return
	}
	c.String(200, "RustDesk API server. The admin UI is not bundled with this server; it runs in the rustdesk-api-web container.")
}

func (i *Index) ConfigJs(c *gin.Context) {
	apiServer := global.Config.Rustdesk.ApiServer
	magicQueryonline := global.Config.Rustdesk.WebclientMagicQueryonline
	tmp := fmt.Sprintf(`localStorage.setItem('api-server', '%v');
const ws2_prefix = 'wc-';
localStorage.setItem(ws2_prefix+'api-server', '%v');

window.webclient_magic_queryonline = %d;
window.ws_host = '%v';
`, apiServer, apiServer, magicQueryonline, global.Config.Rustdesk.WsHost)
	//	tmp := `
	//localStorage.setItem('api-server', "` + apiServer + `")
	//const ws2_prefix = 'wc-'
	//localStorage.setItem(ws2_prefix+'api-server', "` + apiServer + `")
	//
	//window.webclient_magic_queryonline = ` + magicQueryonline + ``

	c.Header("Content-Type", "application/javascript")
	c.String(200, tmp)
}
