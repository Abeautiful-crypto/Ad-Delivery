package handler

import (
	"net/http"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/internal/middleware"
	"github.com/yunhesheng/ad-delivery/internal/service"
)

// 角色常量：真实系统只允许从 JWT claim 读取，请求体/query 中的角色一律忽略。
const (
	RoleAdvertiser = "ADVERTISER"
	RoleMedia      = "MEDIA"
	RoleAdmin      = "ADMIN"
)

// RoleGuard 由 middleware.RequireRole 提供，F1.1 允许为空（放行）。
type RoleGuard func(roles ...string) gin.HandlerFunc

// Deps 是路由装配依赖。F1.2 起注入真实 JWT / RBAC 中间件。
type Deps struct {
	AuthRequired gin.HandlerFunc
	RequireRole  RoleGuard
	Global       gin.HandlersChain
	Tokens       *middleware.TokenService
	Events       EventSink
	Contracts    *service.ContractService
	Campaigns    *service.CampaignService
	Accounts     *service.AccountService
	State        StateSyncer
}

func (d Deps) authMW() gin.HandlerFunc {
	if d.AuthRequired == nil {
		return func(c *gin.Context) { c.Next() }
	}
	return d.AuthRequired
}

func (d Deps) roleMW(roles ...string) gin.HandlerFunc {
	if d.RequireRole == nil {
		return func(c *gin.Context) { c.Next() }
	}
	return d.RequireRole(roles...)
}

// NewRouter 构建四端路由分组：admin / advertiser / media / open。
//
// 分组互不串：广告主不挂媒体与平台路由，媒体不挂计划路由，
// 平台没有「发起合约」路由（铁律 9）。
func NewRouter(deps Deps) *gin.Engine {
	r := gin.New()
	r.Use(Recovery())
	if len(deps.Global) > 0 {
		r.Use(deps.Global...)
	}

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})
	r.GET("/favicon.ico", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	r.GET("/api-docs/openapi.yaml", func(c *gin.Context) {
		c.File("docs/openapi.yaml")
	})

	// 原型文件托管（白名单）：SPA 原型视图内嵌使用。
	prototype := func(c *gin.Context) {
		name := c.Param("name")
		allowed := map[string]bool{
			"01_广告主端.html": true, "02_媒体端.html": true,
			"03_管理后台.html": true, "04_C端用户.html": true,
		}
		if !allowed[name] {
			c.Status(http.StatusNotFound)
			return
		}
		c.File(filepath.Join("docs", "prototype", name))
	}
	r.GET("/prototypes/:name", prototype)

	v1 := r.Group("/api/v1")

	authG := v1.Group("/auth")
	{
		authG.POST("/login", deps.login)
		authG.GET("/me", deps.authMW(), deps.me)
	}

	adv := v1.Group("/advertiser", deps.authMW(), deps.roleMW(RoleAdvertiser))
	{
		adv.POST("/accounts", notImplemented)
		// 充值走真实账务：写 recharge_record + 更新余额（余额只由这里变更）。
		// 路径中的 id 必须等于 JWT subject，否则视为越权。
		adv.POST("/accounts/:id/recharge", deps.rechargeAccount)
		adv.POST("/campaigns", deps.createCampaign)
		adv.GET("/campaigns/:id", deps.getCampaign)
		adv.POST("/units", notImplemented)
		adv.POST("/creatives", notImplemented)
		adv.POST("/contracts", deps.createContract)
		adv.POST("/contracts/:id/withdraw", notImplemented)
		// 原型整份状态同步：计划/单元/创意的提交动作落 MySQL。
		adv.GET("/sync", deps.advertiserPull)
		adv.PUT("/sync", deps.advertiserPush)
		// 创意素材上传：返回 object_key，数据库只存 key 不存二进制。
		adv.POST("/assets", deps.uploadAsset)
	}

	media := v1.Group("/media", deps.authMW(), deps.roleMW(RoleMedia))
	{
		media.POST("/slots", notImplemented)
		media.POST("/contracts/:id/confirm", deps.confirmContract)
		// 广告位注册/改底价/删除的提交动作落 MySQL。
		media.GET("/sync", deps.mediaPull)
		media.PUT("/sync", deps.mediaPush)
	}

	admin := v1.Group("/admin", deps.authMW(), deps.roleMW(RoleAdmin))
	{
		// 平台只监督履约：没有 POST /admin/contracts（发起合约属广告主）。
		admin.POST("/audits/:creativeId/decision", notImplemented)
		// 审核结论（创意审核、广告位审核）落 MySQL。
		admin.GET("/sync", deps.adminPull)
		admin.PUT("/sync", deps.adminPush)
	}

	open := v1.Group("/open")
	{
		// C 端 / SDK：无 JWT，后续以 X-App-Key 校验。
		open.POST("/bid", notImplemented)
		open.POST("/events", deps.reportEvent)
		// 可投放结构（广告位/计划/单元/创意），C 端启动时拉取。
		open.GET("/feed", deps.openFeed)
		// 素材公开读取（只读、key 白名单校验）。
		open.GET("/assets/:key", deps.serveAsset)
	}

	// 四端页面：直接返回对应原型 HTML（单文件、CSS/JS/素材全部内联），
	// 不叠加 iframe、登录框、视图切换浮条等任何外壳。
	for _, page := range []struct{ prefix, file string }{
		{"/advertiser", "01_广告主端.html"},
		{"/media", "02_媒体端.html"},
		{"/admin", "03_管理后台.html"},
		{"/consumer", "04_C端用户.html"},
	} {
		servePrototypePage(r, page.prefix, page.file)
	}

	return r
}

func servePrototypePage(r *gin.Engine, prefix, file string) {
	path := filepath.Join("docs", "prototype", file)
	r.GET(prefix, func(c *gin.Context) { c.File(path) })
	r.GET(prefix+"/*filepath", func(c *gin.Context) { c.File(path) })
}

func notImplemented(c *gin.Context) {
	Fail(c, 501, CodeNotImplemented, "endpoint will be implemented in a later feature point")
}
