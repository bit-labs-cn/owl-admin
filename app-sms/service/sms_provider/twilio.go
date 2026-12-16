package sms_provider

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/twilio/twilio-go"
	twilioApi "github.com/twilio/twilio-go/rest/api/v2010"
)

type TwilioProvider struct {
	client     *twilio.RestClient
	configJSON string
}

type twilioConfig struct {
	AccountSID string `json:"accountSid"`
	AuthToken  string `json:"authToken"`
	FromNumber string `json:"fromNumber"`
}

func init() { Register("twilio", func() SmsProvider { return &TwilioProvider{} }) }

func (p *TwilioProvider) Name() string { return "Twilio" }
func (p *TwilioProvider) Code() string { return "twilio" }

func (p *TwilioProvider) Init(configJSON string) error {
	p.configJSON = configJSON
	var cfg twilioConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("twilio config parse: %w", err)
	}
	p.client = twilio.NewRestClientWithParams(twilio.ClientParams{
		Username: cfg.AccountSID,
		Password: cfg.AuthToken,
	})
	return nil
}

func (p *TwilioProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	var cfg twilioConfig
	_ = json.Unmarshal([]byte(p.configJSON), &cfg)

	params := &twilioApi.CreateMessageParams{}
	params.SetTo(req.Phone)
	params.SetFrom(cfg.FromNumber)
	params.SetBody(req.Content) // Twilio 使用完整内容而非模板

	resp, err := p.client.Api.CreateMessage(params)
	if err != nil {
		return nil, fmt.Errorf("twilio send: %w", err)
	}
	if resp.Sid == nil {
		return nil, fmt.Errorf("twilio: empty SID in response")
	}
	status := ""
	if resp.Status != nil {
		status = *resp.Status
	}
	// Twilio 初始状态可能是 queued/sending
	if status == "failed" || status == "undelivered" {
		errMsg := ""
		if resp.ErrorMessage != nil {
			errMsg = *resp.ErrorMessage
		}
		return nil, fmt.Errorf("twilio send failed: %s", errMsg)
	}
	return &SendResult{ProviderMsgID: *resp.Sid, Cost: 0.050}, nil
}

func (p *TwilioProvider) QueryStatus(ctx context.Context, providerMsgID string) (string, error) {
	var cfg twilioConfig
	_ = json.Unmarshal([]byte(p.configJSON), &cfg)

	resp, err := p.client.Api.FetchMessage(providerMsgID, &twilioApi.FetchMessageParams{})
	if err != nil {
		return "unknown", fmt.Errorf("twilio query: %w", err)
	}
	if resp.Status != nil {
		switch *resp.Status {
		case "delivered":
			return "delivered", nil
		case "sent":
			return "sent", nil
		case "failed", "undelivered":
			return "failed", nil
		default:
			return "sending", nil
		}
	}
	return "unknown", nil
}
