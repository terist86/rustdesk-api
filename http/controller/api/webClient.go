package api

import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/http/response/api"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"net"
	"strings"
	"time"
)

type WebClient struct {
}

// ServerConfig 服务配置
// @Tags WEBCLIENT
// @Summary 服务配置
// @Description 服务配置,给webclient提供api-server
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /server-config [get]
// @Security token
func (i *WebClient) ServerConfig(c *gin.Context) {
	u := service.AllService.UserService.CurUser(c)

	peers := map[string]*api.WebClientPeerPayload{}
	abs := service.AllService.AddressBookService.ListByUserIdAndCollectionId(u.Id, 0, 1, 100)
	for _, ab := range abs.AddressBooks {
		pp := &api.WebClientPeerPayload{}
		pp.FromAddressBook(ab)
		peers[ab.Id] = pp
	}
	response.Success(
		c,
		gin.H{
			"id_server": global.Config.Rustdesk.IdServer,
			"key":       global.Config.Rustdesk.Key,
			"peers":     peers,
		},
	)
}

// SharedPeer 分享的peer
// @Tags WEBCLIENT
// @Summary 分享的peer
// @Description 分享的peer
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /shared-peer [post]
func (i *WebClient) SharedPeer(c *gin.Context) {
	j := &gin.H{}
	c.ShouldBindJSON(j)
	t := (*j)["share_token"].(string)
	if t == "" {
		response.Fail(c, 101, "share_token is required")
		return
	}
	sr := service.AllService.AddressBookService.SharedPeer(t)
	if sr == nil || sr.Id == 0 {
		response.Fail(c, 101, "share not found")
		return
	}
	if sr.Expire != 0 {
		//判断是否过期,created_at + expire > now
		ca := time.Time(sr.CreatedAt)
		if ca.Add(time.Second * time.Duration(sr.Expire)).Before(time.Now()) {
			//过期删除记录
			service.AllService.AddressBookService.RemoveShareGrants(sr.Id)
			response.Fail(c, 101, "share expired")
			return
		}
	}

	ab := service.AllService.AddressBookService.InfoByUserIdAndId(sr.UserId, sr.PeerId)
	if ab.RowId == 0 {
		response.Fail(c, 101, "peer not found")
		return
	}
	pp := &api.WebClientPeerPayload{}
	pp.FromShareRecord(sr)
	pp.Info.Username = ab.Username
	pp.Info.Hostname = ab.Hostname
	response.Success(c, gin.H{
		"id_server": global.Config.Rustdesk.IdServer,
		"key":       global.Config.Rustdesk.Key,
		"peer":      pp,
	})
}

// QuerySharePeer 查询 ShareByWebClient PeerId
// @Tags WEBCLIENT
// @Summary 查询分享的 PeerId 是否存在
// @Description 查询 PeerId 是否在全局缓存中存在
// @Accept  json
// @Produce  json
// @Param peer_id query string true "PeerId"
// @Param conn_type query string true "连接类型(default_conn,file_transfer,terminal)"
// @Success 200 {object} response.Response
// @Failure 400 {object} response.Response
// @Failure 404 {object} response.Response
// @Router /query-share-peer [get]
func (i *WebClient) QuerySharePeer(c *gin.Context) {
	// hbbs calls this without credentials, and a call uses up the share slot.
	// Only accept direct calls from the configured networks.
	if !shareQueryAllowed(c) {
		global.Logger.Warn("query-share-peer refused from ", c.Request.RemoteAddr)
		response.Fail(c, 403, "forbidden")
		return
	}
	peerId := c.Query("peer_id")
	if peerId == "" {
		response.Fail(c, 400, "peer_id is required")
		return
	}

	connType := c.Query("conn_type")
	if connType == "" {
		response.Fail(c, 400, "conn_type is required")
		return
	}

	exists := service.AllService.AddressBookService.ConsumeShareByWebClientId(peerId, connType)
	if !exists {
		response.Fail(c, 404, "peer not found")
		return
	}

	response.Success(c, gin.H{"peer_id": peerId})
}

// ServerConfigV2 服务配置
// @Tags WEBCLIENT_V2
// @Summary 服务配置
// @Description 服务配置,给webclient提供api-server
// @Accept  json
// @Produce  json
// @Success 200 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /server-config-v2 [get]
// @Security token
func (i *WebClient) ServerConfigV2(c *gin.Context) {
	response.Success(
		c,
		gin.H{
			"id_server": global.Config.Rustdesk.IdServer,
			"key":       global.Config.Rustdesk.Key,
		},
	)
}

var proxyHeaders = []string{
	"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Real-IP",
	"X-Client-IP", "True-Client-IP", "CF-Connecting-IP", "Fastly-Client-IP", "X-Cluster-Client-IP",
}

// shareQueryAllowed reports whether the request comes straight from an allowed
// network. It uses the TCP peer (c.RemoteIP), never forwarding headers, and
// refuses anything that passed through a reverse proxy: behind a proxy every
// request would come from the proxy's (private) address.
func shareQueryAllowed(c *gin.Context) bool {
	// Presence, not value: an empty header still means a proxy. Headers that
	// no listed proxy sets are not detected, the TCP peer check still applies.
	for _, h := range proxyHeaders {
		if len(c.Request.Header.Values(h)) > 0 {
			return false
		}
	}
	ip := net.ParseIP(c.RemoteIP())
	if ip == nil {
		return false
	}
	for _, cidr := range strings.Split(global.Config.Rustdesk.ShareQueryAllow, ",") {
		cidr = strings.TrimSpace(cidr)
		if cidr == "" {
			continue
		}
		_, n, err := net.ParseCIDR(cidr)
		if err == nil && n.Contains(ip) {
			return true
		}
	}
	return false
}
