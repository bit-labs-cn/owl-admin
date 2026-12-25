package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"

	"bit-labs.cn/owl-admin/app/tenant"
	"github.com/redis/go-redis/v9"
)

var ErrOAuthNotFound = errors.New("oauth record not found")

type OAuthAuthCodeData struct {
	Code                string    `json:"code"`
	GrantID             uint      `json:"grant_id,omitempty"`
	ClientID            string    `json:"client_id"`
	UserID              uint      `json:"user_id"`
	RedirectURI         string    `json:"redirect_uri"`
	Scope               string    `json:"scope"`
	Nonce               string    `json:"nonce,omitempty"`
	CodeChallenge       string    `json:"code_challenge,omitempty"`
	CodeChallengeMethod string    `json:"code_challenge_method,omitempty"`
	AuthTime            time.Time `json:"auth_time,omitempty"`
	Used                bool      `json:"used"`
	ExpiresAt           time.Time `json:"expires_at"`
}

type OAuthRefreshTokenData struct {
	TokenHash string    `json:"token_hash"`
	FamilyID  string    `json:"family_id,omitempty"`
	GrantID   uint      `json:"grant_id,omitempty"`
	ClientID  string    `json:"client_id"`
	UserID    uint      `json:"user_id"`
	Scope     string    `json:"scope"`
	ExpiresAt time.Time `json:"expires_at"`
}

type SSOSessionData struct {
	TenantID          string    `json:"tenant_id,omitempty"`
	SessionID         string    `json:"session_id"`
	UserID            uint      `json:"user_id"`
	IP                string    `json:"ip"`
	UserAgent         string    `json:"user_agent"`
	AuthTime          time.Time `json:"auth_time"`
	AuthorizedClients []string  `json:"authorized_clients,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
	ExpiresAt         time.Time `json:"expires_at"`
}

type usedRefreshTokenRecord struct {
	FamilyID  string    `json:"family_id"`
	GrantID   uint      `json:"grant_id"`
	ExpiresAt time.Time `json:"expires_at"`
}

type OAuthPendingData struct {
	Provider       string    `json:"provider"`
	ProviderName   string    `json:"provider_name"`
	ProviderUserID string    `json:"provider_user_id"`
	Username       string    `json:"username"`
	Nickname       string    `json:"nickname"`
	Email          string    `json:"email"`
	Phone          string    `json:"phone"`
	RawJSON        string    `json:"raw_json"`
	MatchedUserID  uint      `json:"matched_user_id,omitempty"`
	MatchedBy      string    `json:"matched_by,omitempty"`
	MatchedHint    string    `json:"matched_hint,omitempty"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// OAuthStore 抽象授权码、Refresh Token、SSO 会话、待绑定身份与令牌撤销黑名单存储。
type OAuthStore interface {
	SaveAuthCode(ctx context.Context, data *OAuthAuthCodeData, ttl time.Duration) error
	ConsumeAuthCode(ctx context.Context, code string) (*OAuthAuthCodeData, error)

	SaveRefreshToken(ctx context.Context, data *OAuthRefreshTokenData, ttl time.Duration) error
	GetRefreshToken(ctx context.Context, tokenHash string) (*OAuthRefreshTokenData, error)
	ConsumeRefreshToken(ctx context.Context, tokenHash string) (*OAuthRefreshTokenData, error)
	DeleteRefreshToken(ctx context.Context, tokenHash string) error
	MarkRefreshTokenUsed(ctx context.Context, tokenHash, familyID string, grantID uint, ttl time.Duration) error
	GetUsedRefreshTokenInfo(ctx context.Context, tokenHash string) (familyID string, grantID uint, ok bool, err error)

	SaveSSOSession(ctx context.Context, data *SSOSessionData, ttl time.Duration) error
	GetSSOSession(ctx context.Context, sid string) (*SSOSessionData, error)
	TouchSSOSessionClient(ctx context.Context, sid, clientID string) error
	DeleteSSOSession(ctx context.Context, sid string) error
	ListActiveSSOSessions(ctx context.Context) ([]*SSOSessionData, error)
	DeleteSSOSessionsByUserID(ctx context.Context, userID uint) error

	TrackGrantRefreshToken(ctx context.Context, grantID uint, tokenHash string, ttl time.Duration) error
	TrackGrantAccessJTI(ctx context.Context, grantID uint, jti string, exp time.Time) error
	RevokeGrantTokens(ctx context.Context, grantID uint) error

	SaveOAuthPending(ctx context.Context, token string, data *OAuthPendingData, ttl time.Duration) error
	GetOAuthPending(ctx context.Context, token string) (*OAuthPendingData, error)
	DeleteOAuthPending(ctx context.Context, token string) error

	SaveBindCode(ctx context.Context, accountKey, code string, ttl time.Duration) error
	GetBindCode(ctx context.Context, accountKey string) (string, error)
	DeleteBindCode(ctx context.Context, accountKey string) error

	RevokeJTI(ctx context.Context, jti string, ttl time.Duration) error
	IsJTIRevoked(ctx context.Context, jti string) (bool, error)
}

// RedisOAuthStore 基于 Redis 的生产级 OAuth2 状态存储。
type RedisOAuthStore struct {
	rdb redis.UniversalClient
}

func NewRedisOAuthStore(rdb redis.UniversalClient) OAuthStore {
	if rdb == nil {
		return NewMemoryOAuthStore()
	}
	return &RedisOAuthStore{rdb: rdb}
}

func (s *RedisOAuthStore) SaveAuthCode(ctx context.Context, data *OAuthAuthCodeData, ttl time.Duration) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, "sso:code:"+data.Code, raw, ttl).Err()
}

func (s *RedisOAuthStore) ConsumeAuthCode(ctx context.Context, code string) (*OAuthAuthCodeData, error) {
	raw, err := s.rdb.GetDel(ctx, "sso:code:"+code).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrOAuthNotFound
	}
	if err != nil {
		return nil, err
	}
	var data OAuthAuthCodeData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if time.Now().After(data.ExpiresAt) {
		return nil, ErrOAuthNotFound
	}
	return &data, nil
}

func (s *RedisOAuthStore) SaveRefreshToken(ctx context.Context, data *OAuthRefreshTokenData, ttl time.Duration) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, "sso:rt:"+data.TokenHash, raw, ttl).Err()
}

func (s *RedisOAuthStore) GetRefreshToken(ctx context.Context, tokenHash string) (*OAuthRefreshTokenData, error) {
	raw, err := s.rdb.Get(ctx, "sso:rt:"+tokenHash).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrOAuthNotFound
	}
	if err != nil {
		return nil, err
	}
	var data OAuthRefreshTokenData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if time.Now().After(data.ExpiresAt) {
		return nil, ErrOAuthNotFound
	}
	return &data, nil
}

func (s *RedisOAuthStore) ConsumeRefreshToken(ctx context.Context, tokenHash string) (*OAuthRefreshTokenData, error) {
	raw, err := s.rdb.GetDel(ctx, "sso:rt:"+tokenHash).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrOAuthNotFound
	}
	if err != nil {
		return nil, err
	}
	var data OAuthRefreshTokenData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if time.Now().After(data.ExpiresAt) {
		return nil, ErrOAuthNotFound
	}
	return &data, nil
}

func (s *RedisOAuthStore) DeleteRefreshToken(ctx context.Context, tokenHash string) error {
	return s.rdb.Del(ctx, "sso:rt:"+tokenHash).Err()
}

func (s *RedisOAuthStore) MarkRefreshTokenUsed(ctx context.Context, tokenHash, familyID string, grantID uint, ttl time.Duration) error {
	if tokenHash == "" || ttl <= 0 {
		return nil
	}
	raw, err := json.Marshal(usedRefreshTokenRecord{
		FamilyID:  familyID,
		GrantID:   grantID,
		ExpiresAt: time.Now().Add(ttl),
	})
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, "sso:rt_used:"+tokenHash, raw, ttl).Err()
}

func (s *RedisOAuthStore) GetUsedRefreshTokenInfo(ctx context.Context, tokenHash string) (string, uint, bool, error) {
	if tokenHash == "" {
		return "", 0, false, nil
	}
	raw, err := s.rdb.Get(ctx, "sso:rt_used:"+tokenHash).Bytes()
	if errors.Is(err, redis.Nil) {
		return "", 0, false, nil
	}
	if err != nil {
		return "", 0, false, err
	}
	var rec usedRefreshTokenRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return "", 0, false, err
	}
	return rec.FamilyID, rec.GrantID, true, nil
}

func (s *RedisOAuthStore) SaveSSOSession(ctx context.Context, data *SSOSessionData, ttl time.Duration) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	pipe := s.rdb.Pipeline()
	pipe.Set(ctx, "sso:sid:"+data.SessionID, raw, ttl)
	pipe.ZAdd(ctx, tenant.Key(tenant.WithID(ctx, data.TenantID), "sso:active_sids"), redis.Z{
		Score:  float64(data.ExpiresAt.Unix()),
		Member: data.SessionID,
	})
	_, err = pipe.Exec(ctx)
	return err
}

func (s *RedisOAuthStore) GetSSOSession(ctx context.Context, sid string) (*SSOSessionData, error) {
	raw, err := s.rdb.Get(ctx, "sso:sid:"+sid).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrOAuthNotFound
	}
	if err != nil {
		return nil, err
	}
	var data SSOSessionData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if time.Now().After(data.ExpiresAt) {
		return nil, ErrOAuthNotFound
	}
	return &data, nil
}

func (s *RedisOAuthStore) TouchSSOSessionClient(ctx context.Context, sid, clientID string) error {
	if sid == "" || clientID == "" {
		return nil
	}
	data, err := s.GetSSOSession(ctx, sid)
	if err != nil || data == nil {
		return err
	}
	if slices.Contains(data.AuthorizedClients, clientID) {
		return nil
	}
	data.AuthorizedClients = append(data.AuthorizedClients, clientID)
	ttl := time.Until(data.ExpiresAt)
	if ttl <= 0 {
		return nil
	}
	return s.SaveSSOSession(ctx, data, ttl)
}

func (s *RedisOAuthStore) DeleteSSOSession(ctx context.Context, sid string) error {
	data, err := s.GetSSOSession(ctx, sid)
	if errors.Is(err, ErrOAuthNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if id, ok := tenant.ID(ctx); ok && data.TenantID != id {
		return ErrOAuthNotFound
	}
	pipe := s.rdb.Pipeline()
	pipe.Del(ctx, "sso:sid:"+sid)
	pipe.ZRem(ctx, tenant.Key(tenant.WithID(ctx, data.TenantID), "sso:active_sids"), sid)
	_, err = pipe.Exec(ctx)
	return err
}

func (s *RedisOAuthStore) ListActiveSSOSessions(ctx context.Context) ([]*SSOSessionData, error) {
	index := tenant.Key(ctx, "sso:active_sids")
	now := float64(time.Now().Unix())
	_ = s.rdb.ZRemRangeByScore(ctx, index, "-inf", strconv.FormatInt(int64(now), 10)).Err()
	sids, err := s.rdb.ZRevRange(ctx, index, 0, -1).Result()
	if err != nil {
		return nil, err
	}
	if len(sids) == 0 {
		return []*SSOSessionData{}, nil
	}
	keys := make([]string, len(sids))
	for i, sid := range sids {
		keys[i] = "sso:sid:" + sid
	}
	vals, err := s.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	var out []*SSOSessionData
	var stale []any
	for i, val := range vals {
		if val == nil {
			stale = append(stale, sids[i])
			continue
		}
		str, ok := val.(string)
		if !ok {
			continue
		}
		var data SSOSessionData
		if err := json.Unmarshal([]byte(str), &data); err != nil || time.Now().After(data.ExpiresAt) {
			stale = append(stale, sids[i])
			continue
		}
		if sessionInTenant(ctx, &data) {
			out = append(out, &data)
		}
	}
	if len(stale) > 0 {
		_ = s.rdb.ZRem(ctx, index, stale...).Err()
	}
	return out, nil
}

func (s *RedisOAuthStore) DeleteSSOSessionsByUserID(ctx context.Context, userID uint) error {
	sessions, err := s.ListActiveSSOSessions(ctx)
	if err != nil {
		return err
	}
	for _, sess := range sessions {
		if sess.UserID == userID {
			_ = s.DeleteSSOSession(ctx, sess.SessionID)
		}
	}
	return nil
}

func grantRTKey(grantID uint) string {
	return fmt.Sprintf("sso:grant:rt:%d", grantID)
}

func grantJTIKey(grantID uint) string {
	return fmt.Sprintf("sso:grant:jti:%d", grantID)
}

func (s *RedisOAuthStore) TrackGrantRefreshToken(ctx context.Context, grantID uint, tokenHash string, ttl time.Duration) error {
	if grantID == 0 || tokenHash == "" {
		return nil
	}
	key := grantRTKey(grantID)
	pipe := s.rdb.Pipeline()
	pipe.SAdd(ctx, key, tokenHash)
	if ttl > 0 {
		pipe.Expire(ctx, key, ttl)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func (s *RedisOAuthStore) TrackGrantAccessJTI(ctx context.Context, grantID uint, jti string, exp time.Time) error {
	if grantID == 0 || jti == "" {
		return nil
	}
	ttl := time.Until(exp)
	if ttl <= 0 {
		return nil
	}
	key := grantJTIKey(grantID)
	pipe := s.rdb.Pipeline()
	pipe.ZRemRangeByScore(ctx, key, "-inf", strconv.FormatInt(time.Now().Unix(), 10))
	pipe.ZAdd(ctx, key, redis.Z{Score: float64(exp.Unix()), Member: jti})
	pipe.Expire(ctx, key, ttl)
	_, err := pipe.Exec(ctx)
	return err
}

func (s *RedisOAuthStore) RevokeGrantTokens(ctx context.Context, grantID uint) error {
	if grantID == 0 {
		return nil
	}
	rtKey := grantRTKey(grantID)
	rtHashes, err := s.rdb.SMembers(ctx, rtKey).Result()
	if err == nil && len(rtHashes) > 0 {
		delKeys := make([]string, 0, len(rtHashes)+1)
		for _, h := range rtHashes {
			delKeys = append(delKeys, "sso:rt:"+h)
		}
		delKeys = append(delKeys, rtKey)
		_ = s.rdb.Del(ctx, delKeys...).Err()
	}

	jtiKey := grantJTIKey(grantID)
	jtis, err := s.rdb.ZRangeWithScores(ctx, jtiKey, 0, -1).Result()
	if err == nil && len(jtis) > 0 {
		now := time.Now()
		for _, item := range jtis {
			jti, ok := item.Member.(string)
			if !ok || jti == "" {
				continue
			}
			exp := time.Unix(int64(item.Score), 0)
			if ttl := exp.Sub(now); ttl > 0 {
				_ = s.RevokeJTI(ctx, jti, ttl)
			}
		}
		_ = s.rdb.Del(ctx, jtiKey).Err()
	}
	return nil
}

func (s *RedisOAuthStore) SaveOAuthPending(ctx context.Context, token string, data *OAuthPendingData, ttl time.Duration) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, "sso:oauth_pending:"+token, raw, ttl).Err()
}

func (s *RedisOAuthStore) GetOAuthPending(ctx context.Context, token string) (*OAuthPendingData, error) {
	raw, err := s.rdb.Get(ctx, "sso:oauth_pending:"+token).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrOAuthNotFound
	}
	if err != nil {
		return nil, err
	}
	var data OAuthPendingData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if time.Now().After(data.ExpiresAt) {
		return nil, ErrOAuthNotFound
	}
	return &data, nil
}

func (s *RedisOAuthStore) DeleteOAuthPending(ctx context.Context, token string) error {
	return s.rdb.Del(ctx, "sso:oauth_pending:"+token).Err()
}

func (s *RedisOAuthStore) SaveBindCode(ctx context.Context, accountKey, code string, ttl time.Duration) error {
	return s.rdb.Set(ctx, "sso:oauth_bind_code:"+accountKey, code, ttl).Err()
}

func (s *RedisOAuthStore) GetBindCode(ctx context.Context, accountKey string) (string, error) {
	val, err := s.rdb.Get(ctx, "sso:oauth_bind_code:"+accountKey).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrOAuthNotFound
	}
	return val, err
}

func (s *RedisOAuthStore) DeleteBindCode(ctx context.Context, accountKey string) error {
	return s.rdb.Del(ctx, "sso:oauth_bind_code:"+accountKey).Err()
}

func (s *RedisOAuthStore) RevokeJTI(ctx context.Context, jti string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	return s.rdb.Set(ctx, "sso:revoked:"+jti, "1", ttl).Err()
}

func (s *RedisOAuthStore) IsJTIRevoked(ctx context.Context, jti string) (bool, error) {
	n, err := s.rdb.Exists(ctx, "sso:revoked:"+jti).Result()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// MemoryOAuthStore 用于无 Redis 依赖的单元测试与本地开发兜底。
type MemoryOAuthStore struct {
	mu        sync.Mutex
	codes     map[string]*OAuthAuthCodeData
	refresh   map[string]*OAuthRefreshTokenData
	sessions  map[string]*SSOSessionData
	pending   map[string]*OAuthPendingData
	bindCodes map[string]struct {
		code string
		exp  time.Time
	}
	revoked   map[string]time.Time
	usedRTs   map[string]usedRefreshTokenRecord
	grantRTs  map[uint]map[string]struct{}
	grantJTIs map[uint]map[string]time.Time
}

func NewMemoryOAuthStore() *MemoryOAuthStore {
	return &MemoryOAuthStore{
		codes:    make(map[string]*OAuthAuthCodeData),
		refresh:  make(map[string]*OAuthRefreshTokenData),
		sessions: make(map[string]*SSOSessionData),
		pending:  make(map[string]*OAuthPendingData),
		bindCodes: make(map[string]struct {
			code string
			exp  time.Time
		}),
		revoked:   make(map[string]time.Time),
		usedRTs:   make(map[string]usedRefreshTokenRecord),
		grantRTs:  make(map[uint]map[string]struct{}),
		grantJTIs: make(map[uint]map[string]time.Time),
	}
}

func (m *MemoryOAuthStore) SaveAuthCode(_ context.Context, data *OAuthAuthCodeData, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *data
	m.codes[data.Code] = &cp
	return nil
}

func (m *MemoryOAuthStore) ConsumeAuthCode(_ context.Context, code string) (*OAuthAuthCodeData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.codes[code]
	if !ok {
		return nil, ErrOAuthNotFound
	}
	delete(m.codes, code)
	if time.Now().After(data.ExpiresAt) {
		return nil, ErrOAuthNotFound
	}
	return data, nil
}

func (m *MemoryOAuthStore) SaveRefreshToken(_ context.Context, data *OAuthRefreshTokenData, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *data
	m.refresh[data.TokenHash] = &cp
	return nil
}

func (m *MemoryOAuthStore) GetRefreshToken(_ context.Context, tokenHash string) (*OAuthRefreshTokenData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.refresh[tokenHash]
	if !ok || time.Now().After(data.ExpiresAt) {
		return nil, ErrOAuthNotFound
	}
	cp := *data
	return &cp, nil
}

func (m *MemoryOAuthStore) ConsumeRefreshToken(_ context.Context, tokenHash string) (*OAuthRefreshTokenData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.refresh[tokenHash]
	if !ok {
		return nil, ErrOAuthNotFound
	}
	delete(m.refresh, tokenHash)
	if time.Now().After(data.ExpiresAt) {
		return nil, ErrOAuthNotFound
	}
	return data, nil
}

func (m *MemoryOAuthStore) DeleteRefreshToken(_ context.Context, tokenHash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.refresh, tokenHash)
	return nil
}

func (m *MemoryOAuthStore) MarkRefreshTokenUsed(_ context.Context, tokenHash, familyID string, grantID uint, ttl time.Duration) error {
	if tokenHash == "" || ttl <= 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.usedRTs[tokenHash] = usedRefreshTokenRecord{
		FamilyID:  familyID,
		GrantID:   grantID,
		ExpiresAt: time.Now().Add(ttl),
	}
	return nil
}

func (m *MemoryOAuthStore) GetUsedRefreshTokenInfo(_ context.Context, tokenHash string) (string, uint, bool, error) {
	if tokenHash == "" {
		return "", 0, false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.usedRTs[tokenHash]
	if !ok || time.Now().After(rec.ExpiresAt) {
		delete(m.usedRTs, tokenHash)
		return "", 0, false, nil
	}
	return rec.FamilyID, rec.GrantID, true, nil
}

func (m *MemoryOAuthStore) SaveSSOSession(_ context.Context, data *SSOSessionData, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *data
	m.sessions[data.SessionID] = &cp
	return nil
}

func (m *MemoryOAuthStore) GetSSOSession(_ context.Context, sid string) (*SSOSessionData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.sessions[sid]
	if !ok || time.Now().After(data.ExpiresAt) {
		delete(m.sessions, sid)
		return nil, ErrOAuthNotFound
	}
	cp := *data
	return &cp, nil
}

func (m *MemoryOAuthStore) TouchSSOSessionClient(_ context.Context, sid, clientID string) error {
	if sid == "" || clientID == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.sessions[sid]
	if !ok || time.Now().After(data.ExpiresAt) {
		delete(m.sessions, sid)
		return ErrOAuthNotFound
	}
	if !slices.Contains(data.AuthorizedClients, clientID) {
		data.AuthorizedClients = append(data.AuthorizedClients, clientID)
	}
	return nil
}

func (m *MemoryOAuthStore) DeleteSSOSession(ctx context.Context, sid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := tenant.ID(ctx); ok && m.sessions[sid] != nil && m.sessions[sid].TenantID != id {
		return ErrOAuthNotFound
	}
	delete(m.sessions, sid)
	return nil
}

func (m *MemoryOAuthStore) ListActiveSSOSessions(ctx context.Context) ([]*SSOSessionData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	var out []*SSOSessionData
	for sid, data := range m.sessions {
		if now.After(data.ExpiresAt) {
			delete(m.sessions, sid)
			continue
		}
		if !sessionInTenant(ctx, data) {
			continue
		}
		cp := *data
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (m *MemoryOAuthStore) DeleteSSOSessionsByUserID(ctx context.Context, userID uint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for sid, data := range m.sessions {
		if data.UserID == userID && sessionInTenant(ctx, data) {
			delete(m.sessions, sid)
		}
	}
	return nil
}

func (m *MemoryOAuthStore) TrackGrantRefreshToken(_ context.Context, grantID uint, tokenHash string, _ time.Duration) error {
	if grantID == 0 || tokenHash == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.grantRTs[grantID] == nil {
		m.grantRTs[grantID] = make(map[string]struct{})
	}
	m.grantRTs[grantID][tokenHash] = struct{}{}
	return nil
}

func (m *MemoryOAuthStore) TrackGrantAccessJTI(_ context.Context, grantID uint, jti string, exp time.Time) error {
	if grantID == 0 || jti == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.grantJTIs[grantID] == nil {
		m.grantJTIs[grantID] = make(map[string]time.Time)
	}
	m.grantJTIs[grantID][jti] = exp
	return nil
}

func (m *MemoryOAuthStore) RevokeGrantTokens(_ context.Context, grantID uint) error {
	if grantID == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for h := range m.grantRTs[grantID] {
		delete(m.refresh, h)
	}
	delete(m.grantRTs, grantID)

	now := time.Now()
	for jti, exp := range m.grantJTIs[grantID] {
		if exp.After(now) {
			m.revoked[jti] = exp
		}
	}
	delete(m.grantJTIs, grantID)
	return nil
}

func (m *MemoryOAuthStore) SaveOAuthPending(_ context.Context, token string, data *OAuthPendingData, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *data
	m.pending[token] = &cp
	return nil
}

func (m *MemoryOAuthStore) GetOAuthPending(_ context.Context, token string) (*OAuthPendingData, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.pending[token]
	if !ok || time.Now().After(data.ExpiresAt) {
		delete(m.pending, token)
		return nil, ErrOAuthNotFound
	}
	cp := *data
	return &cp, nil
}

func (m *MemoryOAuthStore) DeleteOAuthPending(_ context.Context, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.pending, token)
	return nil
}

func (m *MemoryOAuthStore) SaveBindCode(_ context.Context, accountKey, code string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bindCodes[accountKey] = struct {
		code string
		exp  time.Time
	}{code: code, exp: time.Now().Add(ttl)}
	return nil
}

func (m *MemoryOAuthStore) GetBindCode(_ context.Context, accountKey string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.bindCodes[accountKey]
	if !ok || time.Now().After(entry.exp) {
		delete(m.bindCodes, accountKey)
		return "", ErrOAuthNotFound
	}
	return entry.code, nil
}

func (m *MemoryOAuthStore) DeleteBindCode(_ context.Context, accountKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.bindCodes, accountKey)
	return nil
}

func (m *MemoryOAuthStore) RevokeJTI(_ context.Context, jti string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.revoked[jti] = time.Now().Add(ttl)
	return nil
}

func (m *MemoryOAuthStore) IsJTIRevoked(_ context.Context, jti string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	exp, ok := m.revoked[jti]
	if !ok {
		return false, nil
	}
	if time.Now().After(exp) {
		delete(m.revoked, jti)
		return false, nil
	}
	return true, nil
}
