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
	s.doSend(ctx, msg, tpl, content, req.Variables)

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
	case model.MessageStatusSent, model.MessageStatusDelivered:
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

	s.doSend(ctx, msg, tpl, content, variables)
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

func (s *SendService) BatchSend(ctx context.Context, req *BatchSendReq) ([]*model.Message, error) {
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

	messages := make([]*model.Message, 0, len(req.Phones))
	for _, phone := range req.Phones {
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
			continue
		}
		s.doSend(ctx, msg, tpl, content, req.Variables)
		messages = append(messages, msg)
	}
	return messages, nil
}

// doSend 核心发送逻辑：通道选择 + 重试 + 轮转
func (s *SendService) doSend(ctx context.Context, msg *model.Message, tpl *model.Template, content string, variables map[string]string) {
	pctx := persistCtx(ctx)
	_ = s.updateMsgStatus(pctx, msg, model.MessageStatusSending, "", "")

	// 获取通道
	channel, err := s.getChannel(pctx, tpl)
	if err != nil {
		_ = s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, "", fmt.Sprintf("获取通道失败: %v", err))
		return
	}

	// 解析通道中的服务商 ID 列表
	providerIDs := parseProviderIDs(channel.ProviderIDs)
	if len(providerIDs) == 0 {
		_ = s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, "", "通道中未配置服务商")
		return
	}

	// 获取服务商列表
	providers, err := s.providerRepo.WithContext(pctx).FindEnabledByIDs(providerIDs)
	if err != nil || len(providers) == 0 {
		_ = s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, "", "无可用服务商")
		return
	}

	// 根据策略排序服务商
	orderedProviders := s.orderProviders(providers, channel.Strategy)

	// 解析服务商模板映射
	tplMap := parseProviderTplMap(tpl.ProviderTplMap)

	// 逐服务商尝试发送（含重试）
	for _, provider := range orderedProviders {
		maxAttempts := channel.RetryCount
		// 号码认证有平台级频控，同一手机号短时间多次调用会返回 biz.FREQUENCY
		if provider.Code == "aliyun_pnvs" {
			maxAttempts = 0
		}
		for attempt := 0; attempt <= maxAttempts; attempt++ {
			if attempt > 0 {
				time.Sleep(time.Duration(channel.RetryInterval) * time.Second)
			}

			// 获取服务商实例
			p, err := sms_provider.Get(provider.Code)
			if err != nil {
				continue
			}
			if err := p.Init(provider.ConfigJSON); err != nil {
				continue
			}

			// 确定服务商侧模板编码
			tplCode := ""
			if v, ok := tplMap[provider.Code]; ok {
				tplCode = v
			} else {
				tplCode = tpl.Code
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
				if sms_provider.IsFrequencyError(err) {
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
			_ = s.messageRepo.WithContext(pctx).Save(msg)
			return
		}
	}

	// 所有服务商均失败
	if strings.TrimSpace(msg.ErrorMsg) == "" {
		msg.ErrorMsg = "所有服务商发送失败"
	}
	_ = s.updateMsgStatus(pctx, msg, model.MessageStatusFailed, msg.ErrorCode, msg.ErrorMsg)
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
