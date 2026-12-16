package repository

import (
	"context"
	"time"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type MessageRepositoryInterface interface {
	Create(m *model.Message) error
	Save(m *model.Message) error
	Detail(id any) (*model.Message, error)
	Delete(ids ...any) error
	Retrieve(page, pageSize int, fn func(tx *gorm.DB)) (count int64, list []model.Message, err error)
	FindByProviderMsgID(providerMsgID string) (*model.Message, error)
	UpdateStatusByProviderMsgID(providerMsgID, status string, deliveredAt *time.Time) error
	CountByDateRange(start, end time.Time) (int64, error)
	CountByStatusAndDateRange(status string, start, end time.Time) (int64, error)
	SumCostByDateRange(start, end time.Time) (float64, error)
	AggregateByDateRange(start, end time.Time) (DateRangeAggregate, error)
	DailyStats(days int) ([]DailyStat, error)
	ProviderStats(start, end time.Time) ([]ProviderStat, error)
	contract.WithContext[MessageRepositoryInterface]
}

// DateRangeAggregate 同一时间窗内的按状态聚合统计。
type DateRangeAggregate struct {
	Total     int64
	Pending   int64
	Sending   int64
	Sent      int64
	Delivered int64
	Failed    int64
	Unknown   int64
	Cost      float64
}

// DailyStat 每日统计
type DailyStat struct {
	Date      string  `json:"date"`
	Total     int64   `json:"total"`
	Sent      int64   `json:"sent"`
	Failed    int64   `json:"failed"`
	Delivered int64   `json:"delivered"`
	Cost      float64 `json:"cost"`
}

// ProviderStat 服务商统计
type ProviderStat struct {
	ProviderCode string  `json:"providerCode"`
	Total        int64   `json:"total"`
	Success      int64   `json:"success"`
	Failed       int64   `json:"failed"`
	Cost         float64 `json:"cost"`
}

type MessageRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.Message]
}

var _ MessageRepositoryInterface = (*MessageRepository)(nil)

func NewMessageRepository(d *gorm.DB) MessageRepositoryInterface {
	return &MessageRepository{db: d, BaseRepository: db.NewBaseRepository[model.Message](d)}
}

func (i *MessageRepository) WithContext(ctx context.Context) MessageRepositoryInterface {
	d := i.db.WithContext(ctx)
	return &MessageRepository{db: d, ctx: ctx, BaseRepository: db.NewBaseRepository[model.Message](d)}
}

func (i *MessageRepository) Create(m *model.Message) error {
	return i.db.WithContext(i.ctx).Create(m).Error
}

func (i *MessageRepository) Save(m *model.Message) error { return i.BaseRepository.Save(m) }

func (i *MessageRepository) Detail(id any) (*model.Message, error) {
	return i.BaseRepository.Detail(id)
}

func (i *MessageRepository) Delete(ids ...any) error {
	return i.BaseRepository.Delete(ids...)
}

func (i *MessageRepository) Retrieve(page, pageSize int, fn func(tx *gorm.DB)) (count int64, list []model.Message, err error) {
	br := db.NewBaseRepository[model.Message](i.db.WithContext(i.ctx))
	return br.Retrieve(page, pageSize, fn)
}

func (i *MessageRepository) FindByProviderMsgID(providerMsgID string) (*model.Message, error) {
	var m model.Message
	err := i.db.WithContext(i.ctx).Where("provider_msg_id = ?", providerMsgID).First(&m).Error
	return &m, err
}

func (i *MessageRepository) UpdateStatusByProviderMsgID(providerMsgID, status string, deliveredAt *time.Time) error {
	updates := map[string]interface{}{"status": status}
	if deliveredAt != nil {
		updates["delivered_at"] = deliveredAt
	}
	return i.db.WithContext(i.ctx).Model(&model.Message{}).
		Where("provider_msg_id = ?", providerMsgID).
		Updates(updates).Error
}

func (i *MessageRepository) CountByDateRange(start, end time.Time) (int64, error) {
	var cnt int64
	err := i.db.WithContext(i.ctx).Model(&model.Message{}).
		Where("created_at >= ? AND created_at < ?", start, end).
		Count(&cnt).Error
	return cnt, err
}

func (i *MessageRepository) CountByStatusAndDateRange(status string, start, end time.Time) (int64, error) {
	var cnt int64
	err := i.db.WithContext(i.ctx).Model(&model.Message{}).
		Where("status = ? AND created_at >= ? AND created_at < ?", status, start, end).
		Count(&cnt).Error
	return cnt, err
}

func (i *MessageRepository) SumCostByDateRange(start, end time.Time) (float64, error) {
	var total float64
	err := i.db.WithContext(i.ctx).Model(&model.Message{}).
		Where("created_at >= ? AND created_at < ?", start, end).
		Select("COALESCE(SUM(cost), 0)").
		Scan(&total).Error
	return total, err
}

func (i *MessageRepository) AggregateByDateRange(start, end time.Time) (DateRangeAggregate, error) {
	type row struct {
		Status string
		Count  int64
		Cost   float64
	}
	var rows []row
	err := i.db.WithContext(i.ctx).Model(&model.Message{}).
		Select("status, COUNT(*) as count, COALESCE(SUM(cost), 0) as cost").
		Where("created_at >= ? AND created_at < ?", start, end).
		Group("status").
		Scan(&rows).Error
	if err != nil {
		return DateRangeAggregate{}, err
	}
	var agg DateRangeAggregate
	for _, r := range rows {
		agg.Total += r.Count
		agg.Cost += r.Cost
		switch r.Status {
		case model.MessageStatusPending:
			agg.Pending += r.Count
		case model.MessageStatusSending:
			agg.Sending += r.Count
		case model.MessageStatusSent:
			agg.Sent += r.Count
		case model.MessageStatusDelivered:
			agg.Delivered += r.Count
		case model.MessageStatusFailed:
			agg.Failed += r.Count
		case model.MessageStatusUnknown:
			agg.Unknown += r.Count
		}
	}
	return agg, nil
}

func (i *MessageRepository) DailyStats(days int) ([]DailyStat, error) {
	if days <= 0 {
		days = 7
	}
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(days - 1))
	var stats []DailyStat
	err := i.db.WithContext(i.ctx).Model(&model.Message{}).
		Select(`
			DATE(created_at) as date,
			COUNT(*) as total,
			SUM(CASE WHEN status IN ('sent','delivered') THEN 1 ELSE 0 END) as sent,
			SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) as failed,
			SUM(CASE WHEN status = 'delivered' THEN 1 ELSE 0 END) as delivered,
			COALESCE(SUM(cost), 0) as cost
		`).
		Where("created_at >= ?", start).
		Group("DATE(created_at)").
		Order("date").
		Scan(&stats).Error
	return stats, err
}

func (i *MessageRepository) ProviderStats(start, end time.Time) ([]ProviderStat, error) {
	var stats []ProviderStat
	err := i.db.WithContext(i.ctx).Model(&model.Message{}).
		Select(`
			provider_code as provider_code,
			COUNT(*) as total,
			SUM(CASE WHEN status IN ('sent','delivered') THEN 1 ELSE 0 END) as success,
			SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) as failed,
			COALESCE(SUM(cost), 0) as cost
		`).
		Where("created_at >= ? AND created_at < ? AND provider_code != ''", start, end).
		Group("provider_code").
		Order("total DESC").
		Scan(&stats).Error
	return stats, err
}
