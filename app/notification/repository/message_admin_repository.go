package repository

import (
	"context"
	"fmt"
	"time"

	"bit-labs.cn/owl-admin/app/notification/model"
	"bit-labs.cn/owl/provider/db/pagesort"
	"gorm.io/gorm"
)

// MessageQuery 是管理端消息记录的筛选条件。
// 数据范围由 GORM 插件在 notification_message 主表上注入，仓储不再接收过滤条件。
type MessageQuery struct {
	Keyword  string
	TypeCode string
	Kind     int
	Page     int
	PageSize int
}

// MessageSummaryDTO 是一条已发消息及其接收统计。
type MessageSummaryDTO struct {
	ID             uint      `json:"id,string"`
	Kind           int       `json:"kind"`
	TypeCode       string    `json:"typeCode"`
	TypeName       string    `json:"typeName"`
	Title          string    `json:"title"`
	SenderID       uint      `json:"senderId,string"`
	SenderName     string    `json:"senderName"`
	RecipientNames []string  `gorm:"-" json:"recipientNames"`
	RecipientCount int64     `json:"recipientCount"`
	ReadCount      int64     `json:"readCount"`
	UnreadCount    int64     `json:"unreadCount"`
	TodoPending    int64     `json:"todoPending"`
	TodoDone       int64     `json:"todoDone"`
	DeliveryFailed int64     `json:"deliveryFailed"`
	CreatedAt      time.Time `json:"createdAt"`
}

// MessageRecipientDTO 是消息详情里的一个接收人及其阅读、待办状态。
type MessageRecipientDTO struct {
	RecipientID uint       `json:"id,string"`
	UserID      uint       `json:"userId,string"`
	UserName    string     `json:"userName"`
	Username    string     `json:"username"`
	Email       string     `json:"email"`
	ReadStatus  int        `json:"readStatus"`
	ReadAt      *time.Time `json:"readAt,omitempty"`
	TodoStatus  int        `json:"todoStatus"`
	DoneAt      *time.Time `json:"doneAt,omitempty"`
}

// MessageDetailDTO 是消息本体与接收人明细。
type MessageDetailDTO struct {
	MessageSummaryDTO
	Content    string                `json:"content"`
	Link       string                `json:"link"`
	DueAt      *time.Time            `json:"dueAt,omitempty"`
	Recipients []MessageRecipientDTO `json:"recipients"`
}

// messageSummaryFields 组装消息概要与接收统计的查询列。
// 失败数取发送记录里状态为失败的行，状态值来自模型常量，避免 SQL 里写死数字。
func messageSummaryFields() string {
	return fmt.Sprintf(`m.id, m.kind, m.type_code,
		COALESCE(t.name, '') as type_name, m.title, m.sender_id, m.created_at,
		COALESCE(u.username, '') as sender_name,
		(SELECT COUNT(*) FROM notification_recipient r WHERE r.message_id = m.id AND r.deleted_at IS NULL) as recipient_count,
		(SELECT COUNT(*) FROM notification_recipient r WHERE r.message_id = m.id AND r.deleted_at IS NULL AND r.read_status = %d) as read_count,
		(SELECT COUNT(*) FROM notification_recipient r WHERE r.message_id = m.id AND r.deleted_at IS NULL AND r.read_status = %d) as unread_count,
		(SELECT COUNT(*) FROM notification_recipient r WHERE r.message_id = m.id AND r.deleted_at IS NULL AND r.todo_status = %d) as todo_pending,
		(SELECT COUNT(*) FROM notification_recipient r WHERE r.message_id = m.id AND r.deleted_at IS NULL AND r.todo_status = %d) as todo_done,
		(SELECT COUNT(*) FROM notification_delivery d WHERE d.message_id = m.id AND d.deleted_at IS NULL AND d.status = %d) as delivery_failed`,
		model.ReadStatusRead, model.ReadStatusUnread,
		model.TodoStatusPending, model.TodoStatusDone,
		model.DeliveryStatusFailed,
	)
}

// ListMessages 按条件分页列出消息及接收统计。
func (r *CatalogRepository) ListMessages(ctx context.Context, q MessageQuery) (int64, []MessageSummaryDTO, error) {
	q.Page, q.PageSize = normalizePage(q.Page, q.PageSize)
	base := r.db.WithContext(ctx).Table("notification_message m").
		Joins("LEFT JOIN notification_type t ON t.code = m.type_code AND t.deleted_at IS NULL").
		Joins("LEFT JOIN admin_user u ON u.id = m.sender_id AND u.deleted_at IS NULL").
		Where("m.deleted_at IS NULL")
	if q.Keyword != "" {
		like := "%" + q.Keyword + "%"
		base = base.Where("m.title LIKE ? OR m.content LIKE ?", like, like)
	}
	if q.TypeCode != "" {
		base = base.Where("m.type_code = ?", q.TypeCode)
	}
	if q.Kind > 0 {
		base = base.Where("m.kind = ?", q.Kind)
	}
	var total int64
	if err := base.Count(&total).Error; err != nil {
		return 0, nil, err
	}
	var list []MessageSummaryDTO
	err := base.Select(messageSummaryFields()).
		Order("m.id desc").
		Offset((q.Page - 1) * q.PageSize).
		Limit(q.PageSize).Scopes(pagesort.Target).
		Scan(&list).Error
	if err != nil {
		return 0, nil, err
	}
	ids := make([]uint, 0, len(list))
	for i := range list {
		ids = append(ids, list[i].ID)
	}
	names, err := messageRecipientNames(ctx, r.db, ids)
	if err != nil {
		return 0, nil, err
	}
	for i := range list {
		list[i].RecipientNames = names[list[i].ID]
		if list[i].RecipientNames == nil {
			list[i].RecipientNames = []string{}
		}
	}
	return total, list, nil
}

// messageRecipientNames 按消息批量查询接收人显示名，保持接收记录顺序并去重。
// 单独查 notification_recipient 让数据范围插件同样作用于接收人。
func messageRecipientNames(ctx context.Context, db *gorm.DB, ids []uint) (map[uint][]string, error) {
	if len(ids) == 0 {
		return map[uint][]string{}, nil
	}
	var rows []struct {
		MessageID uint   `gorm:"column:message_id"`
		UserID    uint   `gorm:"column:user_id"`
		UserName  string `gorm:"column:user_name"`
	}
	err := db.WithContext(ctx).Table("notification_recipient r").
		Joins("LEFT JOIN admin_user u ON u.id = r.user_id AND u.deleted_at IS NULL").
		Where("r.message_id IN ? AND r.deleted_at IS NULL", ids).
		Select("r.message_id, r.user_id, COALESCE(NULLIF(u.nickname, ''), u.username, '') as user_name").
		Order("r.id asc").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	names := make(map[uint][]string, len(ids))
	seen := make(map[uint]map[uint]struct{}, len(ids))
	for _, row := range rows {
		if seen[row.MessageID] == nil {
			seen[row.MessageID] = make(map[uint]struct{}, 1)
		}
		if _, ok := seen[row.MessageID][row.UserID]; ok {
			continue
		}
		seen[row.MessageID][row.UserID] = struct{}{}
		name := row.UserName
		if name == "" {
			name = fmt.Sprintf("未知用户(%d)", row.UserID)
		}
		names[row.MessageID] = append(names[row.MessageID], name)
	}
	return names, nil
}

// FindMessageSummary 查询单条消息的概要。数据范围由插件在 notification_message 上过滤。
func (r *CatalogRepository) FindMessageSummary(ctx context.Context, id uint) (*MessageSummaryDTO, error) {
	var row MessageSummaryDTO
	tx := r.db.WithContext(ctx).Table("notification_message m").
		Joins("LEFT JOIN notification_type t ON t.code = m.type_code AND t.deleted_at IS NULL").
		Joins("LEFT JOIN admin_user u ON u.id = m.sender_id AND u.deleted_at IS NULL").
		Where("m.id = ? AND m.deleted_at IS NULL", id)
	err := tx.Select(messageSummaryFields()).
		Scan(&row).Error
	if err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, nil
	}
	names, err := messageRecipientNames(ctx, r.db, []uint{row.ID})
	if err != nil {
		return nil, err
	}
	row.RecipientNames = names[row.ID]
	if row.RecipientNames == nil {
		row.RecipientNames = []string{}
	}
	return &row, nil
}

// FindMessageDetail 返回消息正文与接收人状态。
// 消息与接收人两张主表分别由插件按别名注入条件，不需要业务传过滤函数。
func (r *CatalogRepository) FindMessageDetail(ctx context.Context, id uint) (*MessageDetailDTO, error) {
	summary, err := r.FindMessageSummary(ctx, id)
	if err != nil || summary == nil {
		return nil, err
	}
	var body struct {
		Content string     `gorm:"column:content"`
		Link    string     `gorm:"column:link"`
		DueAt   *time.Time `gorm:"column:due_at"`
	}
	if err := r.db.WithContext(ctx).Table("notification_message").
		Select("content, link, due_at").
		Where("id = ?", id).
		Scan(&body).Error; err != nil {
		return nil, err
	}

	var recipients []MessageRecipientDTO
	rq := r.db.WithContext(ctx).Table("notification_recipient r").
		Joins("LEFT JOIN admin_user u ON u.id = r.user_id AND u.deleted_at IS NULL").
		Where("r.message_id = ? AND r.deleted_at IS NULL", id)
	err = rq.Select(`r.id, r.user_id, COALESCE(NULLIF(u.nickname, ''), u.username, '') as user_name,
			COALESCE(u.username, '') as username, COALESCE(u.email, '') as email,
			r.read_status, r.read_at, r.todo_status, r.done_at`).
		Order("r.read_status asc, r.id asc").
		Scan(&recipients).Error
	if err != nil {
		return nil, err
	}

	return &MessageDetailDTO{
		MessageSummaryDTO: *summary,
		Content:           body.Content,
		Link:              body.Link,
		DueAt:             body.DueAt,
		Recipients:        recipients,
	}, nil
}
