package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	"gorm.io/gorm"
)

type OAuthGrantQuery struct {
	Page     int
	PageSize int
	ClientID string
	UserID   uint
	Status   *int
	Keyword  string
}

type OAuthGrantVO struct {
	model.OAuthGrant
	Username   string `json:"username"`
	Nickname   string `json:"nickname"`
	Avatar     string `json:"avatar"`
	ClientName string `json:"client_name"`
	ClientLogo string `json:"client_logo"`
}

type SSOSessionVO struct {
	SessionID string    `json:"session_id"`
	UserID    uint      `json:"user_id"`
	Username  string    `json:"username"`
	Nickname  string    `json:"nickname"`
	Avatar    string    `json:"avatar"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"user_agent"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
}

type OAuthGrantService struct {
	grantRepo  repository.OAuthGrantRepositoryInterface
	clientRepo repository.OAuthClientRepositoryInterface
	userRepo   repository.UserRepositoryInterface
	dataScope  *DataScopeService
	store      OAuthStore
}

func NewOAuthGrantService(
	grantRepo repository.OAuthGrantRepositoryInterface,
	clientRepo repository.OAuthClientRepositoryInterface,
	userRepo repository.UserRepositoryInterface,
	dataScope *DataScopeService,
	store OAuthStore,
) *OAuthGrantService {
	return &OAuthGrantService{
		grantRepo:  grantRepo,
		clientRepo: clientRepo,
		userRepo:   userRepo,
		dataScope:  dataScope,
		store:      store,
	}
}

// RecordAuthorization 创建或更新用户对客户端的有效授权记录。
func (s *OAuthGrantService) RecordAuthorization(ctx context.Context, userID uint, clientID, scope, grantType, ip, ua string) (*model.OAuthGrant, error) {
	if s == nil || userID == 0 || clientID == "" {
		return nil, nil
	}
	now := time.Now()
	if grantType == "" {
		grantType = "authorization_code"
	}
	existing, err := s.grantRepo.WithContext(ctx).FindActiveByUserAndClient(userID, clientID)
	if err == nil && existing != nil {
		existing.Scope = model.MergeScopes(existing.Scope, scope)
		existing.GrantType = grantType
		existing.LastAuthorizedAt = now
		if ip != "" {
			existing.IP = ip
		}
		if ua != "" {
			existing.UserAgent = ua
		}
		if err := s.grantRepo.WithContext(ctx).Save(existing); err != nil {
			return nil, err
		}
		return existing, nil
	}

	grant := &model.OAuthGrant{
		UserID:           userID,
		ClientID:         clientID,
		Scope:            strings.TrimSpace(scope),
		GrantType:        grantType,
		Status:           model.OAuthGrantStatusActive,
		IP:               ip,
		UserAgent:        ua,
		LastAuthorizedAt: now,
	}
	if err := s.grantRepo.WithContext(ctx).Save(grant); err != nil {
		return nil, err
	}
	return grant, nil
}

// HasActiveConsent 检查用户是否已对客户端授予过包含 requestedScope 的有效授权。
func (s *OAuthGrantService) HasActiveConsent(ctx context.Context, userID uint, clientID, requestedScope string) (*model.OAuthGrant, bool) {
	if s == nil || userID == 0 || clientID == "" {
		return nil, false
	}
	grant, err := s.grantRepo.WithContext(ctx).FindActiveByUserAndClient(userID, clientID)
	if err != nil || grant == nil {
		return nil, false
	}
	return grant, grant.CoversScopes(requestedScope)
}

// IsGrantActive 检查指定授权记录是否仍有效。
func (s *OAuthGrantService) IsGrantActive(ctx context.Context, grantID uint) bool {
	if s == nil || grantID == 0 {
		return true
	}
	grant, err := s.grantRepo.WithContext(ctx).FindByID(grantID)
	if err != nil || grant == nil {
		return false
	}
	return grant.Status == model.OAuthGrantStatusActive
}

// TouchGrantUsed 更新授权记录的最近使用时间。
func (s *OAuthGrantService) TouchGrantUsed(ctx context.Context, grantID uint) {
	if s == nil || grantID == 0 {
		return
	}
	now := time.Now()
	_ = s.grantRepo.WithContext(ctx).UpdateFields(grantID, map[string]any{
		"last_used_at": &now,
	})
}

// Retrieve 分页查询授权记录并聚合用户与应用展示信息。
// 数据范围由插件在 admin_oauth_grant 上过滤，关键词命中的用户也已被限制在可见范围内。
func (s *OAuthGrantService) Retrieve(ctx context.Context, q *OAuthGrantQuery) (int64, []OAuthGrantVO, error) {
	if q == nil {
		q = &OAuthGrantQuery{Page: 1, PageSize: 20}
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = 20
	}

	filter, err := s.grantFilter(ctx, q)
	if err != nil {
		return 0, nil, err
	}
	count, list, err := s.grantRepo.WithContext(ctx).Retrieve(q.Page, q.PageSize, filter)
	if err != nil {
		return 0, nil, err
	}
	return count, s.enrichGrants(ctx, list), nil
}

// ClearRevoked 清除当前租户和数据范围内符合筛选条件的已撤销记录。
func (s *OAuthGrantService) ClearRevoked(ctx context.Context, keyword, clientID string) (int64, error) {
	filter, err := s.grantFilter(ctx, &OAuthGrantQuery{Keyword: keyword, ClientID: clientID})
	if err != nil {
		return 0, err
	}
	return s.grantRepo.WithContext(ctx).DeleteRevoked(filter)
}

// 列表和清除共用筛选条件，关键词查询失败时不执行删除。
func (s *OAuthGrantService) grantFilter(ctx context.Context, q *OAuthGrantQuery) (func(*gorm.DB), error) {
	var matchedUserIDs []uint
	var matchedClientIDs []string
	keyword := strings.TrimSpace(q.Keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		if _, users, err := s.userRepo.WithContext(ctx).Retrieve(0, 0, func(db *gorm.DB) {
			db.Where("username LIKE ? OR nickname LIKE ? OR email LIKE ?", like, like, like)
		}); err != nil {
			return nil, err
		} else {
			for _, u := range users {
				matchedUserIDs = append(matchedUserIDs, u.ID)
			}
		}
		if _, clients, err := s.clientRepo.WithContext(ctx).Retrieve(0, 0, func(db *gorm.DB) {
			db.Where("name LIKE ? OR client_id LIKE ?", like, like)
		}); err != nil {
			return nil, err
		} else {
			for _, c := range clients {
				matchedClientIDs = append(matchedClientIDs, c.ClientID)
			}
		}
		if len(matchedUserIDs) == 0 && len(matchedClientIDs) == 0 {
			return func(db *gorm.DB) { db.Where("1 = 0") }, nil
		}
	}

	return func(db *gorm.DB) {
		if cid := strings.TrimSpace(q.ClientID); cid != "" {
			db.Where("client_id = ?", cid)
		}
		if q.UserID > 0 {
			db.Where("user_id = ?", q.UserID)
		}
		if q.Status != nil {
			db.Where("status = ?", *q.Status)
		}
		if keyword != "" {
			switch {
			case len(matchedUserIDs) > 0 && len(matchedClientIDs) > 0:
				db.Where("(user_id IN ? OR client_id IN ?)", matchedUserIDs, matchedClientIDs)
			case len(matchedUserIDs) > 0:
				db.Where("user_id IN ?", matchedUserIDs)
			default:
				db.Where("client_id IN ?", matchedClientIDs)
			}
		}
	}, nil
}

// ListMyAuthorizations 返回当前用户所有有效授权记录。
func (s *OAuthGrantService) ListMyAuthorizations(ctx context.Context, userID uint) ([]OAuthGrantVO, error) {
	list, err := s.grantRepo.WithContext(ctx).ListActiveByUserID(userID)
	if err != nil {
		return nil, err
	}
	return s.enrichGrants(ctx, list), nil
}

// RevokeGrant 撤销指定授权记录并立即吊销关联令牌。
func (s *OAuthGrantService) RevokeGrant(ctx context.Context, grantID uint, operatorID uint, reason string) error {
	grant, err := s.grantRepo.WithContext(ctx).FindByID(grantID)
	if err != nil {
		return err
	}
	return s.revokeEntity(ctx, grant, operatorID, reason)
}

// RevokeMyGrant 允许用户自主撤销属于自己的授权记录。
func (s *OAuthGrantService) RevokeMyGrant(ctx context.Context, userID uint, grantID uint) error {
	grant, err := s.grantRepo.WithContext(ctx).FindByID(grantID)
	if err != nil {
		return err
	}
	if grant.UserID != userID {
		return errors.New("无权撤销他人的授权记录")
	}
	return s.revokeEntity(ctx, grant, userID, "用户自主撤销")
}

// RevokeByClientID 撤销指定客户端下的全部有效授权。
func (s *OAuthGrantService) RevokeByClientID(ctx context.Context, clientID string, operatorID uint, reason string) (int, error) {
	if s == nil || strings.TrimSpace(clientID) == "" {
		return 0, nil
	}
	list, err := s.grantRepo.WithContext(ctx).ListActiveByClientID(strings.TrimSpace(clientID))
	if err != nil {
		return 0, err
	}
	revoked := 0
	for i := range list {
		if err := s.revokeEntity(ctx, &list[i], operatorID, reason); err == nil {
			revoked++
		}
	}
	return revoked, nil
}

func (s *OAuthGrantService) revokeEntity(ctx context.Context, grant *model.OAuthGrant, operatorID uint, reason string) error {
	if grant.Status == model.OAuthGrantStatusRevoked {
		return nil
	}
	now := time.Now()
	grant.Status = model.OAuthGrantStatusRevoked
	grant.RevokedAt = &now
	grant.RevokedBy = operatorID
	grant.RevokeReason = strings.TrimSpace(reason)
	if grant.RevokeReason == "" {
		grant.RevokeReason = "管理员撤销授权"
	}
	if err := s.grantRepo.WithContext(ctx).Save(grant); err != nil {
		return err
	}
	if s.store != nil {
		_ = s.store.RevokeGrantTokens(ctx, grant.ID)
	}
	return nil
}

// CountActiveByClientIDs 统计各客户端当前有效授权数量。
func (s *OAuthGrantService) CountActiveByClientIDs(ctx context.Context, clientIDs []string) (map[string]int64, error) {
	if s == nil {
		return map[string]int64{}, nil
	}
	return s.grantRepo.WithContext(ctx).CountActiveByClientIDs(clientIDs)
}

// ListSSOSessions 返回当前活跃的 SSO 会话列表（可按 userID 过滤）。
func (s *OAuthGrantService) ListSSOSessions(ctx context.Context, userID uint) ([]SSOSessionVO, error) {
	if s.store == nil {
		return []SSOSessionVO{}, nil
	}
	sessions, err := s.store.ListActiveSSOSessions(ctx)
	if err != nil {
		return nil, err
	}
	// 会话存在 Redis 里，插件管不到内存数据，仍在内存里按数据范围过滤。
	visibleUsers, err := s.dataScope.VisibleUserIDs(ctx)
	if err != nil {
		return nil, err
	}
	userIDs := make([]uint, 0, len(sessions))
	seen := make(map[uint]struct{})
	for _, sess := range sessions {
		if !sessionInTenant(ctx, sess) {
			continue
		}
		if userID > 0 && sess.UserID != userID {
			continue
		}
		if visibleUsers != nil {
			if _, ok := visibleUsers[sess.UserID]; !ok {
				continue
			}
		}
		if _, ok := seen[sess.UserID]; !ok {
			seen[sess.UserID] = struct{}{}
			userIDs = append(userIDs, sess.UserID)
		}
	}
	userMap := s.loadUserMap(ctx, userIDs)

	out := make([]SSOSessionVO, 0, len(sessions))
	for _, sess := range sessions {
		if !sessionInTenant(ctx, sess) {
			continue
		}
		if userID > 0 && sess.UserID != userID {
			continue
		}
		if visibleUsers != nil {
			if _, ok := visibleUsers[sess.UserID]; !ok {
				continue
			}
		}
		vo := SSOSessionVO{
			SessionID: sess.SessionID,
			UserID:    sess.UserID,
			IP:        sess.IP,
			UserAgent: sess.UserAgent,
			CreatedAt: sess.CreatedAt,
			ExpiresAt: sess.ExpiresAt,
		}
		if u, ok := userMap[sess.UserID]; ok {
			vo.Username = u.Username
			vo.Nickname = u.Nickname
			vo.Avatar = u.Avatar
		}
		out = append(out, vo)
	}
	return out, nil
}

// RevokeSSOSession 强制下线指定 SSO 会话。会话所属用户必须在数据范围内。
func (s *OAuthGrantService) RevokeSSOSession(ctx context.Context, sid string) error {
	if s.store == nil || strings.TrimSpace(sid) == "" {
		return nil
	}
	sid = strings.TrimSpace(sid)

	sess, err := s.store.GetSSOSession(ctx, sid)
	if errors.Is(err, ErrOAuthNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !sessionInTenant(ctx, sess) {
		return DataScopeDenied()
	}
	if scope, scoped := datascope.ScopeFromContext(ctx); scoped && !scope.Unrestricted && !scope.AllowsUser(sess.UserID, s.userDeptIDs(ctx, sess.UserID)) {
		return DataScopeDenied()
	}
	return s.store.DeleteSSOSession(ctx, sid)
}

func sessionInTenant(ctx context.Context, sess *SSOSessionData) bool {
	tid, _ := tenant.ID(ctx)
	return sess != nil && tid == sess.TenantID
}

// RevokeAllSSOSessions 一键下线当前数据范围内的全部活跃 SSO 会话（可选保留 keepSID）。
func (s *OAuthGrantService) RevokeAllSSOSessions(ctx context.Context, keepSID string) (int, error) {
	if s == nil || s.store == nil {
		return 0, nil
	}
	sessions, err := s.store.ListActiveSSOSessions(ctx)
	if err != nil {
		return 0, err
	}
	var visibleUsers map[uint]struct{}
	if s.dataScope != nil {
		visibleUsers, err = s.dataScope.VisibleUserIDs(ctx)
		if err != nil {
			return 0, err
		}
	}
	keepSID = strings.TrimSpace(keepSID)
	revoked := 0
	for _, sess := range sessions {
		if !sessionInTenant(ctx, sess) {
			continue
		}
		if keepSID != "" && sess.SessionID == keepSID {
			continue
		}
		if visibleUsers != nil {
			if _, ok := visibleUsers[sess.UserID]; !ok {
				continue
			}
		}
		if err := s.store.DeleteSSOSession(ctx, sess.SessionID); err != nil {
			return revoked, err
		}
		revoked++
	}
	return revoked, nil
}

// userDeptIDs 取用户所属部门，供会话下线时判断数据范围。
func (s *OAuthGrantService) userDeptIDs(ctx context.Context, userID uint) []uint {
	user, err := s.userRepo.WithContext(ctx).FindById(userID)
	if err != nil {
		return nil
	}
	ids := make([]uint, 0, len(user.Depts))
	for _, dept := range user.Depts {
		ids = append(ids, dept.ID)
	}
	return ids
}

// ListMySSOSessions 返回当前用户仍有效的 SSO 会话，并用 currentSID 标出本机。
func (s *OAuthGrantService) ListMySSOSessions(ctx context.Context, userID uint, currentSID string) ([]SSOSessionVO, error) {
	if s == nil || s.store == nil || userID == 0 {
		return []SSOSessionVO{}, nil
	}
	sessions, err := s.store.ListActiveSSOSessions(ctx)
	if err != nil {
		return nil, err
	}
	currentSID = strings.TrimSpace(currentSID)
	out := make([]SSOSessionVO, 0)
	for _, sess := range sessions {
		if !sessionInTenant(ctx, sess) {
			continue
		}
		if sess.UserID != userID {
			continue
		}
		out = append(out, SSOSessionVO{
			SessionID: sess.SessionID,
			UserID:    sess.UserID,
			IP:        sess.IP,
			UserAgent: sess.UserAgent,
			CreatedAt: sess.CreatedAt,
			ExpiresAt: sess.ExpiresAt,
			Current:   currentSID != "" && sess.SessionID == currentSID,
		})
	}
	return out, nil
}

// RevokeMySSOSession 下线当前用户自己的一台登录设备。会话不属于该用户时拒绝。
func (s *OAuthGrantService) RevokeMySSOSession(ctx context.Context, userID uint, sid string) error {
	sid = strings.TrimSpace(sid)
	if s == nil || s.store == nil || sid == "" || userID == 0 {
		return errors.New("会话不存在或已失效")
	}
	sess, err := s.store.GetSSOSession(ctx, sid)
	if err != nil || sess == nil {
		return errors.New("会话不存在或已失效")
	}
	if !sessionInTenant(ctx, sess) || sess.UserID != userID {
		return errors.New("无权下线他人的登录设备")
	}
	return s.store.DeleteSSOSession(ctx, sid)
}

// RevokeOtherSSOSessions 下线当前用户除 keepSID 以外的登录设备，返回下线数量。
func (s *OAuthGrantService) RevokeOtherSSOSessions(ctx context.Context, userID uint, keepSID string) (int, error) {
	if s == nil || s.store == nil || userID == 0 {
		return 0, nil
	}
	sessions, err := s.store.ListActiveSSOSessions(ctx)
	if err != nil {
		return 0, err
	}
	keepSID = strings.TrimSpace(keepSID)
	revoked := 0
	for _, sess := range sessions {
		if !sessionInTenant(ctx, sess) {
			continue
		}
		if sess.UserID != userID || sess.SessionID == keepSID {
			continue
		}
		if err := s.store.DeleteSSOSession(ctx, sess.SessionID); err != nil {
			return revoked, err
		}
		revoked++
	}
	return revoked, nil
}

func (s *OAuthGrantService) enrichGrants(ctx context.Context, list []model.OAuthGrant) []OAuthGrantVO {
	if len(list) == 0 {
		return []OAuthGrantVO{}
	}
	userIDs := make([]uint, 0, len(list))
	userSeen := make(map[uint]struct{})
	clientIDs := make([]string, 0, len(list))
	clientSeen := make(map[string]struct{})
	for _, item := range list {
		if _, ok := userSeen[item.UserID]; !ok {
			userSeen[item.UserID] = struct{}{}
			userIDs = append(userIDs, item.UserID)
		}
		if _, ok := clientSeen[item.ClientID]; !ok {
			clientSeen[item.ClientID] = struct{}{}
			clientIDs = append(clientIDs, item.ClientID)
		}
	}

	userMap := s.loadUserMap(ctx, userIDs)
	clientMap := s.loadClientMap(ctx, clientIDs)

	out := make([]OAuthGrantVO, 0, len(list))
	for _, item := range list {
		vo := OAuthGrantVO{OAuthGrant: item}
		if u, ok := userMap[item.UserID]; ok {
			vo.Username = u.Username
			vo.Nickname = u.Nickname
			vo.Avatar = u.Avatar
		}
		if c, ok := clientMap[item.ClientID]; ok {
			vo.ClientName = c.Name
			vo.ClientLogo = c.Logo
		}
		out = append(out, vo)
	}
	return out
}

func (s *OAuthGrantService) loadUserMap(ctx context.Context, ids []uint) map[uint]model.User {
	res := make(map[uint]model.User, len(ids))
	if len(ids) == 0 {
		return res
	}
	_, users, err := s.userRepo.WithContext(ctx).Retrieve(0, 0, func(db *gorm.DB) {
		db.Where("id IN ?", ids)
	})
	if err != nil {
		return res
	}
	for _, u := range users {
		res[u.ID] = u
	}
	return res
}

func (s *OAuthGrantService) loadClientMap(ctx context.Context, clientIDs []string) map[string]model.OAuthClient {
	res := make(map[string]model.OAuthClient, len(clientIDs))
	if len(clientIDs) == 0 {
		return res
	}
	_, clients, err := s.clientRepo.WithContext(ctx).Retrieve(0, 0, func(db *gorm.DB) {
		db.Where("client_id IN ?", clientIDs)
	})
	if err != nil {
		return res
	}
	for _, c := range clients {
		res[c.ClientID] = c
	}
	return res
}
