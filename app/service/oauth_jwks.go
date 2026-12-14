package service

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	jwtlib "github.com/golang-jwt/jwt/v5"
)

const defaultJWKSKeyPath = "storage/sso/jwks.pem"

// OAuthJWKSManager 管理 OIDC RS256 签名私钥与 JWKS 公钥集导出。
type OAuthJWKSManager struct {
	mu      sync.RWMutex
	privKey *rsa.PrivateKey
	kid     string
}

// NewOAuthJWKSManager 初始化 JWKS 密钥管理器。
// 优先读取环境变量 OWL_SSO_JWKS_PRIVATE_KEY（PEM 原文或文件路径），其次读取 storage/sso/jwks.pem；
// 若均不存在则自动生成 RSA-2048 密钥对并持久化到磁盘（不可写时回退为内存密钥）。
func NewOAuthJWKSManager(keyPath string) (*OAuthJWKSManager, error) {
	if raw := strings.TrimSpace(os.Getenv("OWL_SSO_JWKS_PRIVATE_KEY")); raw != "" {
		if strings.Contains(raw, "BEGIN ") {
			priv, err := parseRSAPrivateKeyPEM([]byte(raw))
			if err != nil {
				return nil, fmt.Errorf("parse OWL_SSO_JWKS_PRIVATE_KEY: %w", err)
			}
			return newJWKSManagerFromKey(priv)
		}
		keyPath = raw
	}
	if strings.TrimSpace(keyPath) == "" {
		keyPath = defaultJWKSKeyPath
	}

	if pemBytes, err := os.ReadFile(keyPath); err == nil {
		if priv, parseErr := parseRSAPrivateKeyPEM(pemBytes); parseErr == nil {
			return newJWKSManagerFromKey(priv)
		}
	}

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate rsa key: %w", err)
	}
	_ = persistRSAPrivateKeyPEM(keyPath, priv)
	return newJWKSManagerFromKey(priv)
}

// NewEphemeralOAuthJWKSManager 创建纯内存 RSA-2048 密钥管理器（适用于单元测试）。
func NewEphemeralOAuthJWKSManager() (*OAuthJWKSManager, error) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate ephemeral rsa key: %w", err)
	}
	return newJWKSManagerFromKey(priv)
}

func newJWKSManagerFromKey(priv *rsa.PrivateKey) (*OAuthJWKSManager, error) {
	if priv == nil {
		return nil, errors.New("rsa private key is nil")
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("marshal public key: %w", err)
	}
	sum := sha256.Sum256(der)
	kid := base64.RawURLEncoding.EncodeToString(sum[:16])
	return &OAuthJWKSManager{
		privKey: priv,
		kid:     kid,
	}, nil
}

func parseRSAPrivateKeyPEM(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("invalid PEM block")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	anyKey, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaKey, ok := anyKey.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("PEM key is not RSA")
	}
	return rsaKey, nil
}

func persistRSAPrivateKeyPEM(path string, priv *rsa.PrivateKey) error {
	if strings.TrimSpace(path) == "" || priv == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	der := x509.MarshalPKCS1PrivateKey(priv)
	data := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: der,
	})
	return os.WriteFile(path, data, 0o600)
}

// KeyID 返回当前激活签名密钥的 kid。
func (m *OAuthJWKSManager) KeyID() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.kid
}

// SignRS256 使用当前 RSA 私钥签发带 kid 头部的 RS256 JWT。
func (m *OAuthJWKSManager) SignRS256(claims jwtlib.Claims) (string, error) {
	m.mu.RLock()
	priv := m.privKey
	kid := m.kid
	m.mu.RUnlock()
	if priv == nil {
		return "", errors.New("jwks private key not initialized")
	}
	token := jwtlib.NewWithClaims(jwtlib.SigningMethodRS256, claims)
	token.Header["kid"] = kid
	return token.SignedString(priv)
}

// VerifyRS256 使用当前公钥验证 RS256 JWT。
func (m *OAuthJWKSManager) VerifyRS256(rawToken string, claims jwtlib.Claims) (*jwtlib.Token, error) {
	m.mu.RLock()
	priv := m.privKey
	m.mu.RUnlock()
	if priv == nil {
		return nil, errors.New("jwks key not initialized")
	}
	return jwtlib.ParseWithClaims(rawToken, claims, func(token *jwtlib.Token) (any, error) {
		if _, ok := token.Method.(*jwtlib.SigningMethodRSA); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return &priv.PublicKey, nil
	})
}

// PublicJWKS 导出符合 RFC 7517 的公钥 JWK Set。
func (m *OAuthJWKSManager) PublicJWKS() map[string]any {
	m.mu.RLock()
	priv := m.privKey
	kid := m.kid
	m.mu.RUnlock()
	if priv == nil {
		return map[string]any{"keys": []any{}}
	}
	pub := &priv.PublicKey
	eBuf := make([]byte, 8)
	binary.BigEndian.PutUint64(eBuf, uint64(pub.E))
	i := 0
	for i < len(eBuf)-1 && eBuf[i] == 0 {
		i++
	}
	return map[string]any{
		"keys": []map[string]any{
			{
				"kty": "RSA",
				"use": "sig",
				"alg": "RS256",
				"kid": kid,
				"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(eBuf[i:]),
			},
		},
	}
}
