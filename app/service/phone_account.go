package service

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	errContract "bit-labs.cn/owl/contract/errors"
	mailerContract "bit-labs.cn/owl/contract/mailer"
	"github.com/redis/go-redis/v9"
)

var mainlandPhonePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

func (i *UserService) SetSMSSender(fn SMSSender) {
	i.smsSender = fn
}

func normalizePhone(raw string) (string, bool) {
	phone := strings.TrimSpace(raw)
	if !mainlandPhonePattern.MatchString(phone) {
		return "", false
	}
	return phone, true
}

func resolveAccount(email, account string) (target string, bySMS bool, err error) {
	raw := strings.TrimSpace(account)
	if raw == "" {
		raw = strings.TrimSpace(email)
	}
	if raw == "" {
		return "", false, errContract.NewBizError("INVALID_ACCOUNT", "请输入手机号或邮箱")
	}
	if strings.Contains(raw, "@") {
		return strings.ToLower(raw), false, nil
	}
	phone, ok := normalizePhone(raw)
	if !ok {
		return "", false, errContract.NewBizError("INVALID_ACCOUNT", "请输入有效的手机号或邮箱")
	}
	return phone, true, nil
}

func (i *UserService) issueCode(ctx context.Context, cooldownPrefix, codePrefix, target string, send func(code string, minutes int) error) error {
	codeTTL, cooldown, err := i.registerTiming(ctx)
	if err != nil {
		return err
	}

	ok, err := i.redisClient.SetNX(ctx, cooldownPrefix+target, "1", cooldown).Result()
	if err != nil {
		return err
	}
	if !ok {
		return EmailCodeTooOften()
	}

	code, err := generateNumericCode(registerCodeLength)
	if err != nil {
		return err
	}
	codeKey := codePrefix + target
	if err = i.redisClient.Set(ctx, codeKey, code, codeTTL).Err(); err != nil {
		return err
	}
	if err = send(code, int(codeTTL.Minutes())); err != nil {
		_ = i.redisClient.Del(ctx, codeKey).Err()
		return err
	}
	return nil
}

func (i *UserService) sendSMS(ctx context.Context, phone, code string, _ int) error {
	if i.smsSender == nil {
		return errContract.NewBizError("SMS_NOT_CONFIGURED", "短信验证码通道暂未启用")
	}
	return i.smsSender(ctx, phone, code)
}

func (i *UserService) sendEmailCode(ctx context.Context, email, subject, code string, minutes int) error {
	body := "您的" + subject + "为：" + code + "，" + strconv.Itoa(minutes) + "分钟内有效。如非本人操作请忽略。"
	htmlBody := "<p>您的" + subject + "为：<strong>" + code + "</strong>，" + strconv.Itoa(minutes) + "分钟内有效。</p><p>如非本人操作请忽略。</p>"
	if err := i.mailer.Send(ctx, &mailerContract.Message{
		To:      []string{email},
		Subject: subject,
		Body:    body,
		HTML:    htmlBody,
	}); err != nil {
		return EmailSendFailed()
	}
	return nil
}

func (i *UserService) registerByPhone(ctx context.Context, phone, code, password, nickName, registerIP string) error {
	l := i.locker.New()
	if err := l.Lock("user:register:" + phone); err != nil {
		return err
	}
	defer l.Unlock()

	codeKey := registerCodeKeyPrefix + phone
	stored, err := i.redisClient.Get(ctx, codeKey).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return EmailCodeInvalid()
		}
		return err
	}
	if stored != code {
		return EmailCodeInvalid()
	}
	if i.userRepo.WithContext(ctx).UniqueByPhone(0, phone) {
		return UserExists()
	}
	if i.userRepo.WithContext(ctx).Unique(0, phone, model.UserSourcePhoneRegister, "") {
		return UserExists()
	}

	now := time.Now()
	user := model.User{
		Username:   phone,
		Phone:      phone,
		Nickname:   strings.TrimSpace(nickName),
		Status:     model.UserStatusEnabled,
		Source:     model.UserSourcePhoneRegister,
		RegisterIP: registerIP,
		VerifiedAt: &now,
	}
	if user.Nickname == "" {
		user.Nickname = phone
	}
	user.SetPassword(password)
	if err = i.userRepo.WithContext(ctx).Save(&user); err != nil {
		return err
	}
	_ = i.redisClient.Del(ctx, codeKey).Err()
	return nil
}
