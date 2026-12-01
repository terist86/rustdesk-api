package my

// Original upstream behavior, used only when app.device-address-books is disabled.
import (
	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http/request/admin"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"gorm.io/gorm"
	"time"
)

func (ct *Peer) legacyList(c *gin.Context) {
	query := &admin.PeerQuery{}
	if err := c.ShouldBindQuery(query); err != nil {
		response.Fail(c, 101, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	u := service.AllService.UserService.CurUser(c)
	if u == nil || u.Id == 0 {
		response.Fail(c, 101, response.TranslateMsg(c, "NoAccess"))
		return
	}
	// The pool of unclaimed devices (ID, hostname, user, IP) is only for admins
	// and, in team mode, for members who file devices into the shared books.
	// Other users see only their own devices, as upstream did.
	showUnclaimed := service.AllService.UserService.IsAdmin(u) || global.Config.App.TeamMode
	res := service.AllService.PeerService.List(query.Page, query.PageSize, "alias", func(tx *gorm.DB) {
		if showUnclaimed {
			tx.Where("user_id = 0 AND alias = ''")
		} else {
			tx.Where("user_id = ?", u.Id)
		}
		if query.TimeAgo > 0 {
			lt := time.Now().Unix() - int64(query.TimeAgo)
			tx.Where("last_online_time < ?", lt)
		}
		if query.TimeAgo < 0 {
			lt := time.Now().Unix() + int64(query.TimeAgo)
			tx.Where("last_online_time > ?", lt)
		}
		if query.Id != "" {
			tx.Where("id like ?", "%"+query.Id+"%")
		}
		if query.Hostname != "" {
			tx.Where("hostname like ?", "%"+query.Hostname+"%")
		}
		if query.Uuids != "" {
			tx.Where("uuid in (?)", query.Uuids)
		}
	})
	response.Success(c, res)
}
