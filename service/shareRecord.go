package service

import (
	"github.com/lejianwen/rustdesk-api/v2/model"
	"gorm.io/gorm"
)

type ShareRecordService struct {
}

// InfoById 根据用户id取用户信息
func (srs *ShareRecordService) InfoById(id uint) *model.ShareRecord {
	u := &model.ShareRecord{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (srs *ShareRecordService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.ShareRecordList) {
	res = &model.ShareRecordList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.ShareRecord{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.ShareRecords)
	return
}

// Create 创建
func (srs *ShareRecordService) Create(u *model.ShareRecord) error {
	res := DB.Create(u).Error
	return res
}

// Delete also closes the share's web-client slots.
func (srs *ShareRecordService) Delete(u *model.ShareRecord) error {
	if err := DB.Delete(u).Error; err != nil {
		return err
	}
	AllService.AddressBookService.RemoveShareGrants(u.Id)
	return nil
}

// Update 更新
func (srs *ShareRecordService) Update(u *model.ShareRecord) error {
	return DB.Model(u).Updates(u).Error
}

// BatchDelete also closes the shares' web-client slots.
func (srs *ShareRecordService) BatchDelete(ids []uint) error {
	if err := DB.Where("id in (?)", ids).Delete(&model.ShareRecord{}).Error; err != nil {
		return err
	}
	AllService.AddressBookService.RemoveShareGrants(ids...)
	return nil
}
