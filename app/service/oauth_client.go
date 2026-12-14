package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"gorm.io/gorm"
)

type CreateOAuthClientReq struct {
	Name                     string   `json:"name" binding:"required"`
	Logo                     string   `json:"logo"`
	ClientType               string   `json:"client_type"`
	RedirectURIs             []string `json:"redirect_uris" binding:"required,min=1"`
	PostLogoutRedirectURIs   []string `json:"post_logout_redirect_uris"`
	BackchannelLogoutURI     string   `json:"backchannel_logout_uri"`
	IDTokenSignedResponseAlg string   `json:"id_token_signed_response_alg"`
	AllowedScopes            string   `json:"allowed_scopes"`
	GrantTypes               string   `json:"grant_types"`
	SkipConsent              bool     `json:"skip_consent"`
	Status                   *int     `json:"status"`
}

type UpdateOAuthClientReq struct {
	Name                     string   `json:"name" binding:"required"`
	Logo                     string   `json:"logo"`
	ClientType               string   `json:"client_type"`
	RedirectURIs             []string `json:"redirect_uris" binding:"required,min=1"`
	PostLogoutRedirectURIs   []string `json:"post_logout_redirect_uris"`
	BackchannelLogoutURI     string   `json:"backchannel_logout_uri"`
	IDTokenSignedResponseAlg string   `json:"id_token_signed_response_alg"`
	AllowedScopes            string   `json:"allowed_scopes"`
	GrantTypes               string   `json:"grant_types"`
	SkipConsent              bool     `json:"skip_consent"`
	Status                   int      `json:"status"`
}

type OAuthClientVO struct {
	model.OAuthClient
	ActiveGrantCount int64 `json:"active_grant_count"`
}

type OAuthClientService struct {
	repo     repository.OAuthClientRepositoryInterface
	grantSvc *OAuthGrantService
}

func NewOAuthClientService(repo repository.OAuthClientRepositoryInterface) *OAuthClientService {
	return &OAuthClientService{repo: repo}
}

func (s *OAuthClientService) SetGrantService(grantSvc *OAuthGrantService) {
	s.grantSvc = grantSvc
}

func (s *OAuthClientService) Create(ctx context.Context, req *CreateOAuthClientReq) (*model.OAuthClient, string, error) {
	clientID, err := randomHexToken(16)
	if err != nil {
		return nil, "", err
	}

	clientType := strings.TrimSpace(req.ClientType)
	if clientType == "" {
		clientType = model.OAuthClientTypeConfidential
	}

	var plainSecret string
	var secretHash string
	if clientType == model.OAuthClientTypeConfidential {
		plainSecret, err = randomHexToken(32)
		if err != nil {
			return nil, "", err
		}
		secretHash = hashSecretSHA256(plainSecret)
	}

	allowedScopes := strings.TrimSpace(req.AllowedScopes)
	if allowedScopes == "" {
		allowedScopes = "openid profile email phone offline_access"
	}
	grantTypes := strings.TrimSpace(req.GrantTypes)
	if grantTypes == "" {
		grantTypes = "authorization_code refresh_token"
	}
	status := model.OAuthClientStatusEnabled
	if req.Status != nil {
		status = *req.Status
	}

	signingAlg := model.OAuthSigningAlgRS256
	if strings.EqualFold(strings.TrimSpace(req.IDTokenSignedResponseAlg), model.OAuthSigningAlgHS256) {
		signingAlg = model.OAuthSigningAlgHS256
	}

	client := &model.OAuthClient{
		ClientID:                 clientID,
		ClientSecretHash:         secretHash,
		ClientType:               clientType,
		Name:                     strings.TrimSpace(req.Name),
		Logo:                     strings.TrimSpace(req.Logo),
		RedirectURIs:             req.RedirectURIs,
		PostLogoutRedirectURIs:   req.PostLogoutRedirectURIs,
		BackchannelLogoutURI:     strings.TrimSpace(req.BackchannelLogoutURI),
		IDTokenSignedResponseAlg: signingAlg,
		AllowedScopes:            allowedScopes,
		GrantTypes:               grantTypes,
		SkipConsent:              req.SkipConsent,
		Status:                   status,
	}
	if err := s.repo.WithContext(ctx).Save(client); err != nil {
		return nil, "", err
	}
	return client, plainSecret, nil
}

func (s *OAuthClientService) Update(ctx context.Context, id uint, req *UpdateOAuthClientReq) (*model.OAuthClient, error) {
	client, err := s.repo.WithContext(ctx).FindByID(id)
	if err != nil {
		return nil, err
	}
	prevStatus := client.Status
	client.Name = strings.TrimSpace(req.Name)
	client.Logo = strings.TrimSpace(req.Logo)
	if strings.TrimSpace(req.ClientType) != "" {
		client.ClientType = strings.TrimSpace(req.ClientType)
	}
	client.RedirectURIs = req.RedirectURIs
	client.PostLogoutRedirectURIs = req.PostLogoutRedirectURIs
	client.BackchannelLogoutURI = strings.TrimSpace(req.BackchannelLogoutURI)
	if strings.EqualFold(strings.TrimSpace(req.IDTokenSignedResponseAlg), model.OAuthSigningAlgHS256) {
		client.IDTokenSignedResponseAlg = model.OAuthSigningAlgHS256
	} else if strings.EqualFold(strings.TrimSpace(req.IDTokenSignedResponseAlg), model.OAuthSigningAlgRS256) {
		client.IDTokenSignedResponseAlg = model.OAuthSigningAlgRS256
	}
	if strings.TrimSpace(req.AllowedScopes) != "" {
		client.AllowedScopes = strings.TrimSpace(req.AllowedScopes)
	}
	if strings.TrimSpace(req.GrantTypes) != "" {
		client.GrantTypes = strings.TrimSpace(req.GrantTypes)
	}
	client.SkipConsent = req.SkipConsent
	client.Status = req.Status

	if err := s.repo.WithContext(ctx).Save(client); err != nil {
		return nil, err
	}
	if prevStatus == model.OAuthClientStatusEnabled && req.Status == model.OAuthClientStatusDisabled && s.grantSvc != nil {
		_, _ = s.grantSvc.RevokeByClientID(ctx, client.ClientID, 0, "客户端已禁用")
	}
	return client, nil
}

func (s *OAuthClientService) ResetSecret(ctx context.Context, id uint) (string, error) {
	client, err := s.repo.WithContext(ctx).FindByID(id)
	if err != nil {
		return "", err
	}
	if client.ClientType == model.OAuthClientTypePublic {
		return "", errors.New("public client does not use client_secret")
	}
	plainSecret, err := randomHexToken(32)
	if err != nil {
		return "", err
	}
	client.ClientSecretHash = hashSecretSHA256(plainSecret)
	if err := s.repo.WithContext(ctx).Save(client); err != nil {
		return "", err
	}
	return plainSecret, nil
}

func (s *OAuthClientService) FindByID(ctx context.Context, id uint) (*model.OAuthClient, error) {
	return s.repo.WithContext(ctx).FindByID(id)
}

func (s *OAuthClientService) Delete(ctx context.Context, ids ...any) error {
	if s.grantSvc != nil && len(ids) > 0 {
		if _, clients, err := s.repo.WithContext(ctx).Retrieve(0, 0, func(tx *gorm.DB) {
			tx.Where("id IN ?", ids)
		}); err == nil {
			for _, c := range clients {
				_, _ = s.grantSvc.RevokeByClientID(ctx, c.ClientID, 0, "客户端已删除")
			}
		}
	}
	return s.repo.WithContext(ctx).Delete(ids...)
}

func (s *OAuthClientService) Retrieve(ctx context.Context, page, pageSize int, keyword string) (int64, []model.OAuthClient, error) {
	return s.repo.WithContext(ctx).Retrieve(page, pageSize, func(tx *gorm.DB) {
		if kw := strings.TrimSpace(keyword); kw != "" {
			tx.Where("name LIKE ? OR client_id LIKE ?", "%"+kw+"%", "%"+kw+"%")
		}
	})
}

func (s *OAuthClientService) RetrieveWithStats(ctx context.Context, page, pageSize int, keyword string) (int64, []OAuthClientVO, error) {
	count, list, err := s.Retrieve(ctx, page, pageSize, keyword)
	if err != nil {
		return 0, nil, err
	}
	clientIDs := make([]string, 0, len(list))
	for _, c := range list {
		clientIDs = append(clientIDs, c.ClientID)
	}
	var counts map[string]int64
	if s.grantSvc != nil {
		counts, _ = s.grantSvc.CountActiveByClientIDs(ctx, clientIDs)
	}
	out := make([]OAuthClientVO, 0, len(list))
	for _, c := range list {
		out = append(out, OAuthClientVO{
			OAuthClient:      c,
			ActiveGrantCount: counts[c.ClientID],
		})
	}
	return count, out, nil
}

func (s *OAuthClientService) VerifySecret(client *model.OAuthClient, plainSecret string) bool {
	if client == nil || client.ClientSecretHash == "" || plainSecret == "" {
		return false
	}
	actual := hashSecretSHA256(plainSecret)
	return subtle.ConstantTimeCompare([]byte(client.ClientSecretHash), []byte(actual)) == 1
}

func hashSecretSHA256(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func randomHexToken(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
