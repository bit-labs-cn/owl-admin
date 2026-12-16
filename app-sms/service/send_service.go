package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl-admin/app-sms/service/sms_provider"
	"bit-labs.cn/owl/provider/redis"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SendVerificationCode 由短信模块内部挑选可用验证码模板、映射验证码/有效期变量并发送。
func (s *SendService) SendVerificationCode(ctx context.Context, phone, code string) error {
	tplCode := "verify_code"
	vars := map[string]string{"code": code}
	if s.templateRepo != nil {
		_, list, err := s.templateRepo.WithContext(ctx).Retrieve(1, 10, func(tx *gorm.DB) {
			tx.Where("status = ?", model.TemplateStatusActive).
				Order("CASE WHEN code IN ('verify_code','bind_code','login_code') THEN 0 WHEN category = 'verification' THEN 1 ELSE 2 END, id ASC")
		})
		if err == nil && len(list) > 0 {
			tplCode = list[0].Code
			if rawVars := strings.TrimSpace(list[0].Variables); rawVars != "" {
				var keys []string
				if json.Unmarshal([]byte(rawVars), &keys) == nil {
					codeAssigned := false
					for _, k := range keys {
						if k == "code" {
							codeAssigned = true
						}
					}
					for _, k := range keys {
						kl := strings.ToLower(k)
						switch {
						case kl == "min" || kl == "minutes" || kl == "time" || kl == "expire":
							vars[k] = "10"
						case !codeAssigned:
							vars[k] = code
							codeAssigned = true
						}
					}
				}
			}
		}
	}
	_, err := s.Send(ctx, &SendReq{
		TemplateCode: tplCode,
		Phone:        phone,
		Variables:    vars,
	})
	return err
}

var (
	// ErrWritebackPendingConfirm 表示外部短信服务商已受理，但本地写回失败，需人工或任务核对状态，禁止直接重发。
	ErrWritebackPendingConfirm = errors.New("sms writeback pending confirm")
)

// WritebackPendingError 描述服务商已受理但本地写回失败的异常。
type WritebackPendingError struct {
	MessageID     uint
	ProviderCode  string
	ProviderMsgID string
	Cause         error
}

func (e *WritebackPendingError) Error() string {
	return fmt.Sprintf("消息 %d 已由服务商 %s 受理（外部单号 %s），但本地写回失败，请先核对状态后再决定是否处理: %v",
		e.MessageID, e.ProviderCode, e.ProviderMsgID, e.Cause)
}

func (e *WritebackPendingError) Unwrap() error {
	return ErrWritebackPendingConfirm
}

// BatchSendItem 记录批量发送中单个号码的结果，索引与请求 Phones 一一对应。
type BatchSendItem struct {
	Index         int            `json:"index"`
	Phone         string         `json:"phone"`
	Created       bool           `json:"created"`
	MessageID     uint           `json:"messageId,string,omitempty"`
	Status        string         `json:"status"`
	ProviderCode  string         `json:"providerCode,omitempty"`
	ProviderMsgID string         `json:"providerMsgId,omitempty"`
	ErrorCode     string         `json:"errorCode,omitempty"`
	ErrorMsg      string         `json:"errorMsg,omitempty"`
	Message       *model.Message `json:"message,omitempty"`
}

// BatchSendResult 汇总一次批量发送的请求数、建单数、受理数、待核对数、失败数及逐项明细。
type BatchSendResult struct {
	BatchNo      string          `json:"batchNo"`
	Total        int             `json:"total"`
	Created      int             `json:"created"`
	Accepted     int             `json:"accepted"`
	Failed       int             `json:"failed"`
	PendingCheck int             `json:"pendingCheck"`
	Items        []BatchSendItem `json:"items"`
}

type SendReq struct {
	TemplateCode string            `json:"templateCode" validate:"required" label:"模板编码"`
	Phone        string            `json:"phone" validate:"required" label:"手机号"`
	Variables    map[string]string `json:"variables" label:"变量"`
	IP           string            `json:"ip" validate:"omitempty" label:"IP"`
}

type BatchSendReq struct {
	TemplateCode string            `json:"templateCode" validate:"required" label:"模板编码"`
	Phones       []string          `json:"phones" validate:"required,min=1,max=100" label:"手机号列表"`
	Variables    map[string]string `json:"variables" label:"变量"`
	IP           string            `json:"ip" validate:"omitempty" label:"IP"`
}

type SendService struct {
	templateRepo repository.TemplateRepositoryInterface
	channelRepo  repository.ChannelRepositoryInterface
	providerRepo repository.ProviderRepositoryInterface
	messageRepo  repository.MessageRepositoryInterface
	locker       redis.LockerFactory
	validate     *validatorv10.Validate
}

func NewSendService(
	templateRepo repository.TemplateRepositoryInterface,
	channelRepo repository.ChannelRepositoryInterface,
	providerRepo repository.ProviderRepositoryInterface,
	messageRepo repository.MessageRepositoryInterface,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
) *SendService {
	return &SendService{
		templateRepo: templateRepo,
		channelRepo:  channelRepo,
		providerRepo: providerRepo,
		messageRepo:  messageRepo,
		locker:       locker,
		validate:     validate,
	}
}

func (s *SendService) Send(ctx context.Context, req *SendReq) (*model.Message, error) {
	if err := s.validate.Struct(req); err != nil {
		return nil, err
	}

	// 查找模板
	tpl, err := s.templateRepo.WithContext(ctx).FindByCode(req.TemplateCode)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, TemplateNotFound()
		}
		return nil, err
	}
	if tpl.Status != model.TemplateStatusActive {
		return nil, TemplateNotActive()
	}

	// 渲染内容
	content := renderTemplate(tpl.Content, req.Variables)

	// 创建消息记录
	batchNo := uuid.New().String()
	msg := &model.Message{
		BatchNo:         batchNo,
		Phone:           req.Phone,
		TemplateID:      tpl.ID,
		TemplateCode:    tpl.Code,
		TemplateContent: tpl.Content,
		VariablesJSON:   toJSON(req.Variables),
		FinalContent:    content,
		Status:          model.MessageStatusPending,
		ChannelID:       tpl.ChannelID,
		IP:              req.IP,
	}
	if err := s.messageRepo.WithContext(ctx).Create(msg); err != nil {
		return nil, err
	}

	// 执行发送
	if err := s.doSend(ctx, msg, tpl, content, req.Variables); err != nil {
		return msg, err
	}

	return s.finalizeSendResult(ctx, msg.ID)
}

func (s *SendService) Resend(ctx context.Context, messageID uint) (*model.Message, error) {
	pctx := persistCtx(ctx)
	msg, err := s.messageRepo.WithContext(pctx).Detail(messageID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, RecordNotFound()
		}
		return nil, err
	}
	switch msg.Status {
	case model.MessageStatusSent, model.MessageStatusDelivered, model.MessageStatusSending, model.MessageStatusUnknown:
		return nil, MessageResendNotAllowed()
	}

	tpl, err := s.templateRepo.WithContext(pctx).Detail(msg.TemplateID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, TemplateNotFound()
		}
		return nil, err
	}
	if tpl.Status != model.TemplateStatusActive {
		return nil, TemplateNotActive()
	}

	variables := parseVariablesJSON(msg.VariablesJSON)
	content := strings.TrimSpace(msg.FinalContent)
	if content == "" {
		content = renderTemplate(tpl.Content, variables)
	}

	msg.Status = model.MessageStatusPending
	msg.ErrorCode = ""
	msg.ErrorMsg = ""
	msg.ProviderID = nil
	msg.ProviderCode = ""
	msg.ProviderMsgID = ""
	msg.SentAt = nil
	msg.DeliveredAt = nil
	msg.Cost = 0
	if err := s.messageRepo.WithContext(pctx).Save(msg); err != nil {
		return nil, err
	}

	if err := s.doSend(ctx, msg, tpl, content, variables); err != nil {
		return msg, err
	}
	return s.finalizeSendResult(ctx, msg.ID)
}

func (s *SendService) finalizeSendResult(ctx context.Context, messageID uint) (*model.Message, error) {
	pctx := persistCtx(ctx)
	updated, err := s.messageRepo.WithContext(pctx).Detail(messageID)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, fmt.Errorf("短信记录不存在")
	}
	if updated.Status == model.MessageStatusUnknown {
		return updated, &WritebackPendingError{
			MessageID:     updated.ID,
			ProviderCode:  updated.ProviderCode,
			ProviderMsgID: updated.ProviderMsgID,
		}
	}
	if updated.Status == model.MessageStatusPending || updated.Status == model.MessageStatusSending {
		errMsg := "发送未完成，请检查短信通道与服务商配置"
		_ = s.updateMsgStatus(pctx, updated, model.MessageStatusFailed, "", errMsg)
		updated.Status = model.MessageStatusFailed
		updated.ErrorMsg = errMsg
		return updated, fmt.Errorf("%s", errMsg)
	}
	if updated.Status == model.MessageStatusFailed {
		errMsg := strings.TrimSpace(updated.ErrorMsg)
		if errMsg == "" {
			errMsg = "短信发送失败"
		}
		return updated, fmt.Errorf("%s", errMsg)
	}
	return updated, nil
}

func (s *SendService) BatchSend(ctx context.Context, req *BatchSendReq) (*BatchSendResult, error) {
	if err := s.validate.Struct(req); err != nil {
		return nil, err
	}

	tpl, err := s.templateRepo.WithContext(ctx).FindByCode(req.TemplateCode)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, TemplateNotFound()
		}
		return nil, err
	}
	if tpl.Status != model.TemplateStatusActive {
		return nil, TemplateNotActive()
	}

	content := renderTemplate(tpl.Content, req.Variables)
	batchNo := uuid.New().String()

	var createErr error
	res := &BatchSendResult{
		BatchNo: batchNo,
		Total:   len(req.Phones),
		Items:   make([]BatchSendItem, 0, len(req.Phones)),
	}
	for idx, phone := range req.Phones {
		msg := &model.Message{
			BatchNo:         batchNo,
			Phone:           phone,
			TemplateID:      tpl.ID,
			TemplateCode:    tpl.Code,
			TemplateContent: tpl.Content,
			VariablesJSON:   toJSON(req.Variables),
			FinalContent:    content,
			Status:          model.MessageStatusPending,
			ChannelID:       tpl.ChannelID,
			IP:              req.IP,
		}
		if err := s.messageRepo.WithContext(ctx).Create(msg); err != nil {
			createErr = err
			res.Failed++
			res.Items = append(res.Items, BatchSendItem{
				Index:    idx,
				Phone:    phone,
				Created:  false,
				Status:   model.MessageStatusFailed,
				ErrorMsg: truncateString(err.Error(), maxErrorMsgLen),
			})
			continue
		}
		res.Created++
		sendErr := s.doSend(ctx, msg, tpl, content, req.Variables)
		if sendErr != nil && strings.TrimSpace(msg.ErrorMsg) == "" {
			msg.ErrorMsg = truncateString(sendErr.Error(), maxErrorMsgLen)
		}
		item := BatchSendItem{
			Index:         idx,
			Phone:         phone,
			Created:       true,
			MessageID:     msg.ID,
			Status:        msg.Status,
			ProviderCode:  msg.ProviderCode,
			ProviderMsgID: msg.ProviderMsgID,
			ErrorCode:     msg.ErrorCode,
			ErrorMsg:      msg.ErrorMsg,
			Message:       msg,
		}
		switch {
		case msg.Status == model.MessageStatusSent || msg.Status == model.MessageStatusDelivered:
			res.Accepted++
		case msg.Status == model.MessageStatusUnknown || errors.Is(sendErr, ErrWritebackPendingConfirm):
			item.Status = model.MessageStatusUnknown
			res.PendingCheck++
		default:
			res.Failed++
		}
		res.Items = append(res.Items, item)
	}
	if res.Created == 0 && createErr != nil {
		return res, fmt.Errorf("批量创建短信失败: %w", createErr)
	}
	return res, nil
}

// doSend 核心发送逻辑：通道选择 + 重试 + 轮转
func (s *SendService) doSend(ctx context.Context, msg *model.Message, tpl *model.Template, content string, variables map[string]string) error {
	pctx := persistCtx(ctx)
	if err := s.updateMsgStatus(pctx, msg, model.MessageStatusSending, "", ""); err != nil {
		return err
	}

	// 获取通道
	channel, err := s.getChannel(pctx, tpl)
	if err != nil {
		return s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, "", fmt.Sprintf("获取通道失败: %v", err))
	}

	// 解析通道中的服务商 ID 列表
	providerIDs := parseProviderIDs(channel.ProviderIDs)
	if len(providerIDs) == 0 {
		return s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, "", "通道中未配置服务商")
	}

	// 获取服务商列表
	providers, err := s.providerRepo.WithContext(pctx).FindEnabledByIDs(providerIDs)
	if err != nil || len(providers) == 0 {
		return s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, "", "无可用服务商")
	}

	// 根据策略排序服务商
	orderedProviders := s.orderProviders(providers, channel.Strategy)

	// 解析服务商模板映射
	tplMap := parseProviderTplMap(tpl.ProviderTplMap)

	// 逐服务商尝试发送（含重试）
	for _, provider := range orderedProviders {
		p, err := sms_provider.Get(provider.Code)
		if err != nil {
			msg.ErrorCode, msg.ErrorMsg = normalizeSendError(err)
			continue
		}
		if err := p.Init(provider.ConfigJSON); err != nil {
			msg.ErrorCode, msg.ErrorMsg = normalizeSendError(err)
			continue
		}

		maxAttempts := sms_provider.ResolveMaxAttempts(p, channel.RetryCount)
		// 确定服务商侧模板编码
		tplCode := tpl.Code
		if v, ok := tplMap[provider.Code]; ok {
			tplCode = v
		}

		for attempt := 0; attempt <= maxAttempts; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
					return s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, "", ctx.Err().Error())
				case <-time.After(time.Duration(channel.RetryInterval) * time.Second):
				}
			}

			sendReq := &sms_provider.SendRequest{
				Phone:        msg.Phone,
				SignName:     "", // 签名由各服务商从自身配置回退（见 aliyun/tencent/huawei provider）
				TemplateCode: tplCode,
				Variables:    variables,
				Content:      content,
			}

			result, err := p.Send(ctx, sendReq)
			if err != nil {
				msg.RetryCount = attempt
				msg.ErrorCode, msg.ErrorMsg = normalizeSendError(err)
				if !sms_provider.ShouldRetrySend(p, err) {
					break
				}
				continue // 重试或切换服务商
			}

			// 发送成功
			now := time.Now()
			msg.ProviderID = &provider.ID
			msg.ProviderCode = provider.Code
			msg.ProviderMsgID = result.ProviderMsgID
			msg.Status = model.MessageStatusSent
			msg.Cost = result.Cost
			msg.SentAt = &now
			msg.RetryCount = attempt
			msg.ErrorMsg = ""
			msg.ErrorCode = ""
			msg.ChannelID = &channel.ID
			if err := s.messageRepo.WithContext(pctx).Save(msg); err != nil {
				msg.Status = model.MessageStatusUnknown
				return &WritebackPendingError{
					MessageID:     msg.ID,
					ProviderCode:  provider.Code,
					ProviderMsgID: result.ProviderMsgID,
					Cause:         err,
				}
			}
			return nil
		}
	}

	// 所有服务商均失败
	if strings.TrimSpace(msg.ErrorMsg) == "" {
		msg.ErrorMsg = "所有服务商发送失败"
	}
	return s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, msg.ErrorCode, msg.ErrorMsg)
}

func (s *SendService) getChannel(ctx context.Context, tpl *model.Template) (*model.Channel, error) {
	if tpl.ChannelID != nil && *tpl.ChannelID > 0 {
		return s.channelRepo.WithContext(ctx).Detail(*tpl.ChannelID)
	}
	return s.channelRepo.WithContext(ctx).FindDefault()
}

func (s *SendService) orderProviders(providers []model.Provider, strategy string) []model.Provider {
	switch strategy {
	case model.ChannelStrategyRandom:
		rand.Shuffle(len(providers), func(i, j int) {
			providers[i], providers[j] = providers[j], providers[i]
		})
	case model.ChannelStrategyRoundRobin:
		// 简化实现：随机起始位置 + 轮转
		if len(providers) > 1 {
			offset := rand.Intn(len(providers))
			result := make([]model.Provider, len(providers))
			for i := range providers {
				result[i] = providers[(i+offset)%len(providers)]
			}
			return result
		}
	case model.ChannelStrategyPriority:
		// 默认顺序即优先级
	default:
		// 默认优先级
	}
	return providers
}

func (s *SendService) updateMsgStatus(ctx context.Context, msg *model.Message, status, errCode, errMsg string) error {
	msg.Status = status
	msg.ErrorMsg = truncateString(errMsg, maxErrorMsgLen)
	if strings.TrimSpace(errCode) != "" {
		msg.ErrorCode = truncateString(errCode, maxErrorCodeLen)
	} else if msg.ErrorMsg != "" {
		msg.ErrorCode = extractProviderErrorCode(msg.ErrorMsg)
	} else {
		msg.ErrorCode = ""
	}
	return s.messageRepo.WithContext(ctx).Save(msg)
}

const (
	maxErrorCodeLen = 64
	maxErrorMsgLen  = 500
)

func normalizeSendError(err error) (code, msg string) {
	if err == nil {
		return "", ""
	}
	msg = truncateString(err.Error(), maxErrorMsgLen)
	code = extractProviderErrorCode(msg)
	return code, msg
}

func extractProviderErrorCode(errMsg string) string {
	errMsg = strings.TrimSpace(errMsg)
	if errMsg == "" {
		return ""
	}
	if start := strings.Index(errMsg, "["); start >= 0 {
		if end := strings.Index(errMsg[start+1:], "]"); end >= 0 {
			return truncateString(errMsg[start+1:start+1+end], maxErrorCodeLen)
		}
	}
	return truncateString(errMsg, maxErrorCodeLen)
}

func truncateString(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes])
}

func persistCtx(ctx context.Context) context.Context {
	return context.WithoutCancel(ctx)
}

func parseVariablesJSON(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]string{}
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return map[string]string{}
	}
	return m
}

// renderTemplate 渲染模板变量 ${var}
func renderTemplate(content string, variables map[string]string) string {
	re := regexp.MustCompile(`\$\{(\w+)\}`)
	return re.ReplaceAllStringFunc(content, func(match string) string {
		key := match[2 : len(match)-1]
		if v, ok := variables[key]; ok {
			return v
		}
		return match
	})
}

func parseProviderIDs(s string) []uint {
	parts := strings.Split(s, ",")
	ids := make([]uint, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		id, err := strconv.ParseUint(p, 10, 64)
		if err == nil {
			ids = append(ids, uint(id))
		}
	}
	return ids
}

func parseProviderTplMap(s string) map[string]string {
	if s == "" {
		return map[string]string{}
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return map[string]string{}
	}
	return m
}

func toJSON(v interface{}) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// IsSendFrequencyError 是否为短信服务商频率限制错误。
func IsSendFrequencyError(err error) bool {
	return sms_provider.IsFrequencyError(err)
}
