package service

import (
	"context"

	"bit-labs.cn/owl-admin/app/notification/model"
)

const (
	skipReasonNotConnected = "未接入"
	skipReasonEmailOff     = "邮件渠道已在系统设置中关闭"
	skipReasonWeComOff     = "企业微信渠道已在系统设置中关闭"
)

// ChannelCapability 描述通知中心各渠道的接入与开关状态，供前端与调度统一消费。
type ChannelCapability struct {
	Code        string `json:"code"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Connected   bool   `json:"connected"`
	Enabled     bool   `json:"enabled"`
	Broadcast   bool   `json:"broadcast"`
}

// ChannelCapabilities 返回服务端当前注册的渠道能力及开关状态。
func (s *NotificationService) ChannelCapabilities(ctx context.Context) []ChannelCapability {
	emailOn, wecomOn, webhook := s.channelGates(ctx)
	return []ChannelCapability{
		{
			Code:        model.ChannelInApp,
			Label:       "站内信",
			Description: "写入收件箱，并实时推送到在线浏览器",
			Connected:   true,
			Enabled:     true,
		},
		{
			Code:        model.ChannelEmail,
			Label:       "邮件",
			Description: "站内用户用账号邮箱，外部人员用填写邮箱",
			Connected:   s.getChannel(model.ChannelEmail) != nil,
			Enabled:     emailOn,
		},
		{
			Code:        model.ChannelWeCom,
			Label:       "企业微信",
			Description: "群机器人推送，整群共用一条消息",
			Connected:   s.getChannel(model.ChannelWeCom) != nil && webhook != "",
			Enabled:     wecomOn,
			Broadcast:   true,
		},
		{
			Code:        model.ChannelSMS,
			Label:       "短信",
			Description: "未接入通知中心发送器时选中会记为跳过",
			Connected:   s.getChannel(model.ChannelSMS) != nil,
			Enabled:     s.getChannel(model.ChannelSMS) != nil,
		},
		{
			Code:        model.ChannelDingTalk,
			Label:       "钉钉",
			Description: "未接入通知中心发送器时选中会记为跳过",
			Connected:   s.getChannel(model.ChannelDingTalk) != nil,
			Enabled:     s.getChannel(model.ChannelDingTalk) != nil,
		},
	}
}

// channelChoice 是一个接收人最终要走的渠道。
type channelChoice struct {
	UserID   uint
	InApp    bool
	Email    bool
	WeCom    bool
	External []string
	Skips    []skipChoice
}

// skipChoice 是没发出去的渠道，仍要留下一条跳过记录。
type skipChoice struct {
	Channel string
	Reason  string
}

// sendPlan 是一条消息在全部接收人上的渠道决定。
type sendPlan struct {
	Users []channelChoice
	WeCom bool
}

// effectiveChannels 决定这条消息实际要尝试的渠道：调用方指定优先，其次类型默认，最后站内信。
func effectiveChannels(requested, defaults []string, typed bool) []string {
	requested = normalizeChannels(requested)
	if len(requested) > 0 {
		return requested
	}
	defaults = normalizeChannels(defaults)
	if typed && len(defaults) > 0 {
		return defaults
	}
	return []string{model.ChannelInApp}
}

// chooseChannels 按调用方指定、类型默认、系统渠道开关和已注册的 ChannelSender 决定渠道。
// 没发出去的渠道一律记入 Skips，让发送记录能解释原因。
func chooseChannels(userIDs []uint, requested, defaults []string, typed bool, emailOn, wecomOn bool, hasSender func(string) bool) sendPlan {
	requested = effectiveChannels(requested, defaults, typed)

	plan := sendPlan{Users: make([]channelChoice, 0, len(userIDs))}
	for _, uid := range userIDs {
		choice := channelChoice{UserID: uid}
		for _, channel := range requested {
			allowed, reason := channelAllowed(channel, emailOn, wecomOn)
			if !allowed {
				choice.Skips = append(choice.Skips, skipChoice{Channel: channel, Reason: reason})
				continue
			}

			if channel == model.ChannelInApp {
				choice.InApp = true
				continue
			}

			if hasSender == nil || !hasSender(channel) {
				choice.Skips = append(choice.Skips, skipChoice{Channel: channel, Reason: skipReasonNotConnected})
				continue
			}

			switch channel {
			case model.ChannelEmail:
				choice.Email = true
			case model.ChannelWeCom:
				choice.WeCom = true
				plan.WeCom = true
			default:
				choice.External = append(choice.External, channel)
			}
		}
		plan.Users = append(plan.Users, choice)
	}

	return plan
}

// channelAllowed 判断这个渠道是否可用。第二个返回值是跳过的原因。
func channelAllowed(channel string, emailOn, wecomOn bool) (bool, string) {
	if channel == model.ChannelEmail && !emailOn {
		return false, skipReasonEmailOff
	}
	if channel == model.ChannelWeCom && !wecomOn {
		return false, skipReasonWeComOff
	}
	return true, ""
}

func normalizeChannels(codes []string) []string {
	if len(codes) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(codes))
	out := make([]string, 0, len(codes))
	for _, code := range codes {
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}

	return out
}

func containsChannel(codes []string, channel string) bool {
	for _, code := range codes {
		if code == channel {
			return true
		}
	}
	return false
}

func dedupeUsers(ids []uint) []uint {
	seen := make(map[uint]struct{}, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}

	return out
}
