package api

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/lejianwen/rustdesk-api/v2/global"
	requstform "github.com/lejianwen/rustdesk-api/v2/http/request/api"
	"github.com/lejianwen/rustdesk-api/v2/http/response"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"net/http"
)

type Peer struct {
}

// SysInfo
// @Tags System
// @Summary 提交系统信息
// @Description 提交系统信息
// @Accept  json
// @Produce  json
// @Param body body requstform.PeerForm true "系统信息表单"
// @Success 200 {string} string "SYSINFO_UPDATED,ID_NOT_FOUND"
// @Failure 500 {object} response.ErrorResponse
// @Router /sysinfo [post]
func (p *Peer) SysInfo(c *gin.Context) {
	f := &requstform.PeerForm{}
	err := c.ShouldBindBodyWith(f, binding.JSON)
	if err != nil {
		response.Error(c, response.TranslateMsg(c, "ParamsError")+err.Error())
		return
	}
	// /api/sysinfo is unauthenticated, so the preset fields are attacker-controlled.
	// They are honoured only when the admin opts in, and only while the device is
	// not yet enrolled (no address book and no alias on the server, and no entry
	// in any of the admin's books, e.g. one added with an empty alias). This also
	// enrolls devices that were known before the option was enabled. Once
	// enrolled, the server is the source of truth: the heartbeat pushes the
	// alias and address book back to the client, and client reports can no
	// longer rename or move the device.
	pe := service.AllService.PeerService.FindById(f.Id)
	applyPreset := global.Config.App.PresetAddressBook && f.PresetAddressBookName != "" &&
		(pe.RowId == 0 || (pe.AbId == 0 && pe.Alias == "" &&
			!service.AllService.AddressBookService.IsInAdminBooks(pe.RowId, f.Id)))
	if pe.RowId == 0 {
		pe = f.ToPeer()
		pe.UserId = service.AllService.UserService.FindLatestUserIdFromLoginLogByUuid(pe.Uuid, pe.Id)
		if applyPreset {
			pe.Alias = f.PresetAddressBookAlias
		}
		err = service.AllService.PeerService.Create(pe)
		if err != nil {
			response.Error(c, response.TranslateMsg(c, "OperationFailed")+err.Error())
			return
		}
	} else {
		fpe := f.ToPeer()
		fpe.RowId = pe.RowId
		fpe.UserId = pe.UserId
		// Without a preset the alias stays empty, so Updates leaves the stored alias untouched.
		if applyPreset {
			fpe.Alias = f.PresetAddressBookAlias
		}
		err = service.AllService.PeerService.Update(fpe)
		if err != nil {
			response.Error(c, response.TranslateMsg(c, "OperationFailed")+err.Error())
			return
		}
	}
	// 根据客户端上报的预设值自动将设备添加到地址簿
	if applyPreset {
		service.AllService.AddressBookService.ApplyPresetToAddressBook(
			pe.RowId, f.Id, f.Os, f.PresetAddressBookName, f.PresetAddressBookAlias, f.Hostname, f.Username,
		)
	}

	//SYSINFO_UPDATED 上传成功
	//ID_NOT_FOUND 下次心跳会上传
	//直接响应文本
	c.String(http.StatusOK, "SYSINFO_UPDATED")
}

// SysInfoVer
// @Tags System
// @Summary 获取系统版本信息
// @Description 获取系统版本信息
// @Accept  json
// @Produce  json
// @Success 200 {string} string ""
// @Failure 500 {object} response.ErrorResponse
// @Router /sysinfo_ver [post]
func (p *Peer) SysInfoVer(c *gin.Context) {
	//读取resources/version文件
	v := service.AllService.AppService.GetAppVersion()
	// 加上启动时间，方便client上传信息
	v = fmt.Sprintf("%s\n%s", v, service.AllService.AppService.GetStartTime())
	c.String(http.StatusOK, v)
}
