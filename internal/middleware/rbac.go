package middleware

import (
	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/pkg/response"
)

// gin.Context 中身份相关键。
const (
	SubjectIDKey = "subject_id"
	RoleKey      = "role"
	ClaimsKey    = "claims"
)

// RequireRole 基于 JWT claim（而非请求体或 query）判定角色。
// 角色不匹配返回 403 FORBIDDEN，并声明未做任何数据改动。
func RequireRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(c *gin.Context) {
		v, ok := c.Get(RoleKey)
		if !ok {
			response.Fail(c, 403, response.CodeForbidden, "forbidden: no authenticated role")
			return
		}
		role, ok := v.(string)
		if !ok {
			response.Fail(c, 403, response.CodeForbidden, "forbidden: invalid role claim")
			return
		}
		if _, ok := allowed[role]; !ok {
			response.Fail(c, 403, response.CodeForbidden, "forbidden: no data changed")
			return
		}
		c.Next()
	}
}
