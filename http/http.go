package http

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/middleware"
	"github.com/lejianwen/rustdesk-api/v2/http/router"
	"github.com/sirupsen/logrus"
	"net/http"
	"strings"
)

// trustedProxies turns gin.trust-proxy into gin's list: empty means loopback
// and private networks, "none" means no proxy.
func trustedProxies(v string) []string {
	v = strings.TrimSpace(v)
	switch v {
	case "":
		v = config.DefaultTrustProxy
	case config.TrustProxyNone:
		return nil
	}
	var res []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			res = append(res, p)
		}
	}
	return res
}

func ApiInit() {
	gin.SetMode(global.Config.Gin.Mode)
	g := gin.New()

	// gin trusts X-Forwarded-For from every peer unless told otherwise, which
	// lets any client choose its IP for the login limiter and logs.
	if err := g.SetTrustedProxies(trustedProxies(global.Config.Gin.TrustProxy)); err != nil {
		panic(err)
	}

	if global.Config.Gin.Mode == gin.ReleaseMode {
		//修改gin Recovery日志 输出为logger的输出点
		if global.Logger != nil {
			gin.DefaultErrorWriter = global.Logger.WriterLevel(logrus.ErrorLevel)
		}
	}
	g.NoRoute(func(c *gin.Context) {
		c.String(http.StatusNotFound, "404 not found")
	})
	g.Use(middleware.Logger(), middleware.Limiter(), gin.Recovery(), middleware.Gzip())
	router.WebInit(g)
	router.Init(g)
	router.ApiInit(g)
	Run(g, global.Config.Gin.ApiAddr)
}
