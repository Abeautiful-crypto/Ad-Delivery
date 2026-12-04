package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/internal/middleware"
)

// 演示账号：P1 阶段尚无账户表，F2.1 接入 MySQL 后替换为真实认证。
type demoAccount struct {
	password string
	id       int64
	role     string
}

// 注意：media_demo 的 subject_id 与 advertiser 一样用 1 —— 演示环境只有一个广告主实体
// 和一个媒体实体，subject_id 直接作为 advertiser.id / media.id 参与外键，不能各自为政。
var demoAccounts = map[string]demoAccount{
	"adv_demo":   {password: "demo1234", id: 1, role: RoleAdvertiser},
	"media_demo": {password: "demo1234", id: 1, role: RoleMedia},
	"admin_demo": {password: "demo1234", id: 3, role: RoleAdmin},
}

// login 校验账号密码并返回 JWT；角色的唯一真相来源是服务端签发的 claim。
func (d Deps) login(c *gin.Context) {
	if d.Tokens == nil {
		Fail(c, 500, CodeInternal, "token service not configured")
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid login body")
		return
	}
	account, ok := demoAccounts[req.Username]
	if !ok || account.password != req.Password {
		Fail(c, 401, CodeUnauthorized, "invalid credentials")
		return
	}
	token, err := d.Tokens.Issue(account.id, account.role)
	if err != nil {
		Fail(c, 500, CodeInternal, "issue token failed")
		return
	}
	OK(c, gin.H{
		"token":      token,
		"role":       account.role,
		"subject_id": account.id,
		"expires_in": 7200,
	})
}

// me 返回当前登录身份：前端路由守卫的角色唯一来源（铁律 5）。
func (d Deps) me(c *gin.Context) {
	claims, ok := c.Get(middleware.ClaimsKey)
	if !ok {
		Fail(c, 401, CodeUnauthorized, "missing claims")
		return
	}
	cl, ok := claims.(*middleware.Claims)
	if !ok {
		Fail(c, 401, CodeUnauthorized, "invalid claims")
		return
	}
	OK(c, gin.H{
		"subject_id":  cl.SubjectID,
		"role":        cl.Role,
		"permissions": []string{},
	})
}
