package middleware

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

// Claims 是 JWT 中的身份声明。role 只能由服务端签发，前端传来的角色一律忽略。
type Claims struct {
	SubjectID int64  `json:"subject_id"`
	Role      string `json:"role"`
	jwt.RegisteredClaims
}

// TokenService 负责签发与校验 JWT。
type TokenService struct {
	secret []byte
	ttl    time.Duration
}

// NewTokenService 构造令牌服务。
func NewTokenService(secret string, ttl time.Duration) *TokenService {
	return &TokenService{secret: []byte(secret), ttl: ttl}
}

// Issue 签发 HS256 令牌。
func (s *TokenService) Issue(subjectID int64, role string) (string, error) {
	now := time.Now()
	claims := Claims{
		SubjectID: subjectID,
		Role:      role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "ad-delivery",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.ttl)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}

// Parse 校验签名与有效期，返回 claim。
func (s *TokenService) Parse(tokenStr string) (*Claims, error) {
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Method.Alg())
		}
		return s.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		return nil, err
	}
	if !parsed.Valid {
		return nil, fmt.Errorf("invalid token")
	}
	return claims, nil
}

// AuthRequired 从 Authorization: Bearer <jwt> 读取身份，注入 subject_id / role / claims。
// 未登录或令牌无效统一返回 401 UNAUTHORIZED。
func (s *TokenService) AuthRequired() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			response.Fail(c, 401, response.CodeUnauthorized, "missing bearer token")
			return
		}
		raw := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		if raw == "" {
			response.Fail(c, 401, response.CodeUnauthorized, "empty bearer token")
			return
		}
		claims, err := s.Parse(raw)
		if err != nil {
			response.Fail(c, 401, response.CodeUnauthorized, "invalid token")
			return
		}
		c.Set(SubjectIDKey, claims.SubjectID)
		c.Set(RoleKey, claims.Role)
		c.Set(ClaimsKey, claims)
		c.Next()
	}
}
