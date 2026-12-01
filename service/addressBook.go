package service

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/model/custom_types"
	"gorm.io/gorm"
	"strings"
	"sync"
	"time"
)

// shareGrants holds, per shared peer ID, the web-client shares hbbs may still
// let through. Each share (share record) has its own grant: the connection
// types it may still use once and the time its link expires (zero time: the
// share does not expire).
type shareGrant struct {
	shareId   uint
	deadline  time.Time
	connTypes map[string]bool
}

var (
	shareGrants   = make(map[string][]*shareGrant)
	shareGrantsMu sync.Mutex
)

// 所有连接类型
var ShareConnTypes = []string{"default_conn", "file_transfer", "terminal"}

type AddressBookService struct {
}

func (s *AddressBookService) Info(id string) *model.AddressBook {
	p := &model.AddressBook{}
	DB.Where("id = ?", id).First(p)
	return p
}

func (s *AddressBookService) InfoByUserIdAndId(userid uint, id string) *model.AddressBook {
	p := &model.AddressBook{}
	DB.Where("user_id = ? and id = ?", userid, id).First(p)
	return p
}

func (s *AddressBookService) InfoByUserIdAndIdAndCid(userid uint, id string, cid uint) *model.AddressBook {
	p := &model.AddressBook{}
	DB.Where("user_id = ? and id = ? and collection_id = ?", userid, id, cid).First(p)
	return p
}
func (s *AddressBookService) InfoByRowId(id uint) *model.AddressBook {
	p := &model.AddressBook{}
	DB.Where("row_id = ?", id).First(p)
	return p
}
func (s *AddressBookService) ListByUserId(userId, page, pageSize uint) (res *model.AddressBookList) {
	res = s.List(page, pageSize, func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
	})
	return
}
func (s *AddressBookService) ListByUserIds(userIds []uint, page, pageSize uint) (res *model.AddressBookList) {
	res = s.List(page, pageSize, func(tx *gorm.DB) {
		tx.Where("user_id in (?)", userIds)
	})
	return
}

// AddAddressBook
func (s *AddressBookService) AddAddressBook(ab *model.AddressBook) error {
	if !global.Config.App.DeviceAddressBooks {
		return s.legacyAddAddressBook(ab)
	}

	return s.CreateEntries([]*model.AddressBook{ab})
}

// UpdateAddressBook
// UpdateAddressBook handles the legacy personal/default book only. Named books
// must survive a client using the old full-snapshot protocol.
func (s *AddressBookService) UpdateAddressBook(abs []*model.AddressBook, userId uint) error {
	if !global.Config.App.DeviceAddressBooks {
		return s.legacyUpdateAddressBook(abs, userId)
	}

	return bookTransaction([]uint{userId}, func(tx *gorm.DB) error {
		var old []*model.AddressBook
		if err := tx.Where("user_id = ? AND collection_id = 0", userId).Find(&old).Error; err != nil {
			return err
		}
		retained := map[string]bool{}
		for _, ab := range abs {
			ab.UserId = userId
			ab.CollectionId = 0
			ab.RowId = 0
			ab.PeerRowId = 0
			if err := validateBook(tx, ab); err != nil {
				return err
			}
			if retained[ab.Id] {
				continue
			}
			retained[ab.Id] = true
			var existing *model.AddressBook
			for _, item := range old {
				if item.Id == ab.Id {
					existing = item
					break
				}
			}
			if existing != nil {
				ab.RowId = existing.RowId
				ab.PeerRowId = existing.PeerRowId
				if err := tx.Model(ab).Select("*").Omit("created_at").Updates(ab).Error; err != nil {
					return err
				}
			} else {
				var peer model.Peer
				if err := tx.Where("id = ?", ab.Id).Find(&peer).Error; err != nil {
					return err
				}
				if peer.RowId != 0 {
					ab.PeerRowId = peer.RowId
					ab.Platform = s.PlatformFromOs(peer.Os)
					ab.Username = peer.Username
					ab.Hostname = peer.Hostname
				}
				if len(ab.Tags) == 0 {
					ab.Tags = []byte("[]")
				}
				if err := tx.Create(ab).Error; err != nil {
					return err
				}
			}
		}
		for _, ab := range old {
			if !retained[ab.Id] {
				if err := tx.Delete(ab).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *AddressBookService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.AddressBookList) {
	res = &model.AddressBookList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.AddressBook{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize)).
		Order("(CASE WHEN alias = '' THEN 0 ELSE 1 END) ASC").
		Order("collection_id ASC").
		Order("alias ASC")
	tx.Find(&res.AddressBooks)
	return
}

func (s *AddressBookService) FromPeer(peer *model.Peer) (a *model.AddressBook) {
	if !global.Config.App.DeviceAddressBooks {
		return s.legacyFromPeer(peer)
	}

	a = &model.AddressBook{}
	a.Id = peer.Address()
	a.PeerRowId = peer.RowId
	a.Alias = peer.Alias
	a.Username = peer.Username
	a.Hostname = peer.Hostname
	a.UserId = peer.UserId
	a.Platform = s.PlatformFromOs(peer.Os)
	return a
}

// Create 创建
func (s *AddressBookService) Create(u *model.AddressBook) error {
	if !global.Config.App.DeviceAddressBooks {
		return s.legacyCreate(u)
	}

	return s.CreateEntries([]*model.AddressBook{u})
}

func (s *AddressBookService) Delete(u *model.AddressBook) error {
	return DB.Delete(u).Error
}

// Update 更新
func (s *AddressBookService) Update(u *model.AddressBook) error {
	return DB.Model(u).Updates(u).Error
}

// UpdateByMap 更新
func (s *AddressBookService) UpdateByMap(u *model.AddressBook, data map[string]interface{}) error {
	return DB.Model(u).Updates(data).Error
}

// UpdateAll 更新
func (s *AddressBookService) UpdateAll(u *model.AddressBook) error {
	if !global.Config.App.DeviceAddressBooks {
		return s.legacyUpdateAll(u)
	}

	return s.UpdateEntry(u)
}

// ShareByWebClient 分享
func (s *AddressBookService) ShareByWebClient(m *model.ShareRecord) error {
	m.ShareToken = uuid.New().String()
	if err := DB.Create(m).Error; err != nil {
		return err
	}
	s.AddShareByWebClientId(m.PeerId, m.Id, m.Expire)
	return nil
}

// AddShareByWebClientId opens all connection types of peer id for one share.
// expireSeconds is the share link's lifetime (0: no expiry; negative: already
// expired, nothing is opened); the slots expire with it.
func (s *AddressBookService) AddShareByWebClientId(id string, shareId uint, expireSeconds int64) {
	if expireSeconds < 0 {
		return
	}
	var deadline time.Time
	if expireSeconds > 0 {
		deadline = time.Now().Add(time.Duration(expireSeconds) * time.Second)
	}
	g := &shareGrant{shareId: shareId, deadline: deadline, connTypes: make(map[string]bool)}
	for _, ct := range ShareConnTypes {
		g.connTypes[ct] = true
	}
	shareGrantsMu.Lock()
	defer shareGrantsMu.Unlock()
	shareGrants[id] = append(shareGrants[id], g)
}

// ConsumeShareByWebClientId uses up connType of one still valid share of peer
// id and reports whether there was one. Expired grants are dropped.
func (s *AddressBookService) ConsumeShareByWebClientId(id string, connType string) bool {
	shareGrantsMu.Lock()
	defer shareGrantsMu.Unlock()
	now := time.Now()
	found := false
	kept := shareGrants[id][:0]
	for _, g := range shareGrants[id] {
		if !g.deadline.IsZero() && !now.Before(g.deadline) {
			continue
		}
		if !found && g.connTypes[connType] {
			delete(g.connTypes, connType)
			found = true
		}
		if len(g.connTypes) > 0 {
			kept = append(kept, g)
		}
	}
	if len(kept) == 0 {
		delete(shareGrants, id)
	} else {
		shareGrants[id] = kept
	}
	return found
}

// RemoveShareGrants drops the slots of the given shares (deleted or expired
// share records); other shares of the same peers keep theirs.
func (s *AddressBookService) RemoveShareGrants(shareIds ...uint) {
	drop := make(map[uint]bool, len(shareIds))
	for _, id := range shareIds {
		drop[id] = true
	}
	shareGrantsMu.Lock()
	defer shareGrantsMu.Unlock()
	for peerId, grants := range shareGrants {
		kept := grants[:0]
		for _, g := range grants {
			if !drop[g.shareId] {
				kept = append(kept, g)
			}
		}
		if len(kept) == 0 {
			delete(shareGrants, peerId)
		} else {
			shareGrants[peerId] = kept
		}
	}
}

// SharedPeer
func (s *AddressBookService) SharedPeer(shareToken string) *model.ShareRecord {
	m := &model.ShareRecord{}
	DB.Where("share_token = ?", shareToken).Last(m)
	return m
}

// PlatformFromOs
func (s *AddressBookService) PlatformFromOs(os string) string {
	if strings.Contains(os, "Android") || strings.Contains(os, "android") {
		return "Android"
	}
	if strings.Contains(os, "Windows") || strings.Contains(os, "windows") {
		return "Windows"
	}
	if strings.Contains(os, "Linux") || strings.Contains(os, "linux") {
		return "Linux"
	}
	if strings.Contains(os, "mac") || strings.Contains(os, "Mac") {
		return "Mac OS"
	}
	return ""
}
func (s *AddressBookService) ListByUserIdAndCollectionId(userId, cid, page, pageSize uint) (res *model.AddressBookList) {
	res = s.List(page, pageSize, func(tx *gorm.DB) {
		tx.Where("user_id = ? and collection_id = ?", userId, cid)
	})
	return
}
func (s *AddressBookService) ListCollection(page, pageSize uint, where func(tx *gorm.DB)) (res *model.AddressBookCollectionList) {
	res = &model.AddressBookCollectionList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.AddressBookCollection{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.AddressBookCollection)
	return
}
func (s *AddressBookService) ListCollectionByIds(ids []uint) (res []*model.AddressBookCollection) {
	DB.Where("id in ?", ids).Find(&res)
	return res
}

func (s *AddressBookService) ListCollectionByUserId(userId uint) (res *model.AddressBookCollectionList) {
	res = s.ListCollection(1, 100, func(tx *gorm.DB) {
		tx.Where("user_id = ?", userId)
	})
	return
}
func (s *AddressBookService) CollectionInfoById(id uint) *model.AddressBookCollection {
	p := &model.AddressBookCollection{}
	DB.Where("id = ?", id).First(p)
	return p
}

func (s *AddressBookService) CollectionReadRules(user *model.User) (res []*model.AddressBookCollectionRule) {
	// personalRules
	var personalRules []*model.AddressBookCollectionRule
	tx2 := DB.Model(&model.AddressBookCollectionRule{})
	tx2.Where("type = ? and to_id = ? and rule > 0", model.ShareAddressBookRuleTypePersonal, user.Id).Find(&personalRules)
	res = append(res, personalRules...)

	//group
	var groupRules []*model.AddressBookCollectionRule
	tx3 := DB.Model(&model.AddressBookCollectionRule{})
	tx3.Where("type = ? and to_id = ? and rule > 0", model.ShareAddressBookRuleTypeGroup, user.GroupId).Find(&groupRules)
	res = append(res, groupRules...)
	return
}

func (s *AddressBookService) UserMaxRule(user *model.User, uid, cid uint) int {
	// ismy?
	if user.Id == uid {
		return model.ShareAddressBookRuleRuleFullControl
	}
	max := 0
	personalRules := &model.AddressBookCollectionRule{}
	tx := DB.Model(personalRules)
	tx.Where("type = ? and collection_id = ? and to_id = ?", model.ShareAddressBookRuleTypePersonal, cid, user.Id).First(&personalRules)
	if personalRules.Id != 0 {
		max = personalRules.Rule
		if max == model.ShareAddressBookRuleRuleFullControl {
			return max
		}
	}

	groupRules := &model.AddressBookCollectionRule{}
	tx2 := DB.Model(groupRules)
	tx2.Where("type = ? and collection_id = ? and to_id = ?", model.ShareAddressBookRuleTypeGroup, cid, user.GroupId).First(&groupRules)
	if groupRules.Id != 0 {
		if groupRules.Rule > max {
			max = groupRules.Rule
		}
		if max == model.ShareAddressBookRuleRuleFullControl {
			return max
		}
	}
	return max
}

func (s *AddressBookService) CheckUserReadPrivilege(user *model.User, uid, cid uint) bool {
	return s.UserMaxRule(user, uid, cid) >= model.ShareAddressBookRuleRuleRead
}
func (s *AddressBookService) CheckUserWritePrivilege(user *model.User, uid, cid uint) bool {
	return s.UserMaxRule(user, uid, cid) >= model.ShareAddressBookRuleRuleReadWrite
}
func (s *AddressBookService) CheckUserFullControlPrivilege(user *model.User, uid, cid uint) bool {
	return s.UserMaxRule(user, uid, cid) >= model.ShareAddressBookRuleRuleFullControl
}

func (s *AddressBookService) CreateCollection(t *model.AddressBookCollection) error {
	return DB.Create(t).Error
}

func (s *AddressBookService) UpdateCollection(t *model.AddressBookCollection) error {
	return DB.Model(t).Updates(t).Error
}

func (s *AddressBookService) DeleteCollection(t *model.AddressBookCollection) error {
	//删除集合下的所有规则、地址簿，再删除集合
	tx := DB.Begin()
	tx.Where("collection_id = ?", t.Id).Delete(&model.AddressBookCollectionRule{})
	tx.Where("collection_id = ?", t.Id).Delete(&model.AddressBook{})
	tx.Delete(t)
	return tx.Commit().Error
}

func (s *AddressBookService) RuleInfoById(u uint) *model.AddressBookCollectionRule {
	p := &model.AddressBookCollectionRule{}
	DB.Where("id = ?", u).First(p)
	return p
}
func (s *AddressBookService) RulePersonalInfoByToIdAndCid(toid, cid uint) *model.AddressBookCollectionRule {
	return s.RuleInfoByToIdAndCid(model.ShareAddressBookRuleTypePersonal, toid, cid)
}
func (s *AddressBookService) RuleInfoByToIdAndCid(t int, toid, cid uint) *model.AddressBookCollectionRule {
	p := &model.AddressBookCollectionRule{}
	DB.Where("type = ? and to_id = ? and collection_id = ?", t, toid, cid).First(p)
	return p
}
func (s *AddressBookService) CreateRule(t *model.AddressBookCollectionRule) error {
	return DB.Create(t).Error
}

func (s *AddressBookService) ListRules(page uint, size uint, f func(tx *gorm.DB)) *model.AddressBookCollectionRuleList {
	res := &model.AddressBookCollectionRuleList{}
	res.Page = int64(page)
	res.PageSize = int64(size)
	tx := DB.Model(&model.AddressBookCollectionRule{})
	if f != nil {
		f(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, size))
	tx.Find(&res.AddressBookCollectionRule)
	return res
}

func (s *AddressBookService) UpdateRule(t *model.AddressBookCollectionRule) error {
	return DB.Model(t).Updates(t).Error
}

func (s *AddressBookService) DeleteRule(t *model.AddressBookCollectionRule) error {
	return DB.Delete(t).Error
}

// IsInAdminBooks reports whether the device already has an entry in any of
// the admin's (user 1) address books. Legacy entries are keyed by device ID,
// device-address-book entries by peer row. It is a security guard, so a
// database error counts as "in a book" (fail closed).
func (s *AddressBookService) IsInAdminBooks(peerRowId uint, peerId string) bool {
	var n int64
	q := DB.Model(&model.AddressBook{}).Where("user_id = 1")
	if peerRowId > 0 {
		q = q.Where("id = ? OR peer_row_id = ?", peerId, peerRowId)
	} else {
		q = q.Where("id = ?", peerId)
	}
	if err := q.Count(&n).Error; err != nil {
		return true
	}
	return n > 0
}

// CheckCollectionOwner 检查Collection的所有者
func (s *AddressBookService) CheckCollectionOwner(uid uint, cid uint) bool {
	p := s.CollectionInfoById(cid)
	return p.UserId == uid
}

// ApplyPresetToAddressBook 根据客户端上报的预设值自动将设备添加到指定地址簿集合
// 参数：
//
//	peerId   - 设备ID
//	os       - 操作系统信息
//	abName   - preset-address-book-name，地址簿集合名称
//	abAlias  - preset-address-book-alias，地址簿中的别名
//	hostname - 主机名（客户端已将 preset-device-name 写入 hostname 字段）
//	username - 用户名（客户端已将 preset-device-username 写入 username 字段）
func (s *AddressBookService) ApplyPresetToAddressBook(peerRowId uint, peerId, os, abName, abAlias, hostname, username string) {
	if !global.Config.App.DeviceAddressBooks {
		s.legacyApplyPresetToAddressBook(peerRowId, peerId, os, abName, abAlias, hostname, username)
		return
	}

	if abName == "" {
		return
	}
	collection := &model.AddressBookCollection{}
	if DB.Where("name = ? AND user_id = 1", abName).First(collection).Error != nil {
		return
	}
	peer := AllService.PeerService.InfoByRowId(peerRowId)
	target := peerId
	if peer.RowId > 0 {
		target = peer.Address()
	}
	ab := &model.AddressBook{Id: target, PeerRowId: peer.RowId, Alias: abAlias, Hostname: hostname, Username: username, Platform: s.PlatformFromOs(os), Tags: custom_types.AutoJson("[]"), UserId: 1, CollectionId: collection.Id}
	// A client re-reporting its preset must not replace a user's local address,
	// alias or memberships. Existing rows are retained by CreateEntries.
	if err := s.CreateEntries([]*model.AddressBook{ab}); err != nil {
		return
	}
	if peer.RowId > 0 {
		_ = AllService.PeerService.UpdateAlias(peer.RowId, collection.Id, abAlias, username, hostname)
	}
}

func (s *AddressBookService) BatchUpdateTags(abs []*model.AddressBook, tags []string) error {
	ids := make([]uint, 0)
	for _, ab := range abs {
		ids = append(ids, ab.RowId)
	}
	tagsv, _ := json.Marshal(tags)
	return DB.Model(&model.AddressBook{}).Where("row_id in ?", ids).Update("tags", tagsv).Error
}
