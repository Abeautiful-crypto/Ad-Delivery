package handler

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/internal/store/mysqlstore"
)

// StateSyncer 是原型整份状态同步的抽象；MySQL 实现见 mysqlstore.StateStore。
// 内存模式不注入该依赖，接口返回 501，原型据此提示「未连接数据库」。
type StateSyncer interface {
	PushAdvertiser(ctx context.Context, advertiserID int64, p mysqlstore.SyncPayload) error
	PullAdvertiser(ctx context.Context, advertiserID int64) (mysqlstore.SyncPayload, error)
	PushMedia(ctx context.Context, mediaID int64, p mysqlstore.SyncPayload) error
	PullMedia(ctx context.Context, mediaID int64) (mysqlstore.SyncPayload, error)
	PushAdmin(ctx context.Context, p mysqlstore.SyncPayload) error
	PullAdmin(ctx context.Context) (mysqlstore.SyncPayload, error)
	Feed(ctx context.Context) (mysqlstore.OpenFeed, error)
}

func (d Deps) syncReady(c *gin.Context) bool {
	if d.State == nil {
		Fail(c, 501, CodeInternal, "state sync requires DB_DRIVER=mysql")
		return false
	}
	return true
}

// advertiserPush：覆盖式写入当前广告主的计划/单元/创意。
func (d Deps) advertiserPush(c *gin.Context) {
	if !d.syncReady(c) {
		return
	}
	var p mysqlstore.SyncPayload
	if err := c.ShouldBindJSON(&p); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid sync payload")
		return
	}
	if err := d.State.PushAdvertiser(c.Request.Context(), subjectID(c), p); err != nil {
		Fail(c, 500, CodeInternal, "sync advertiser failed: "+err.Error())
		return
	}
	OK(c, gin.H{"synced": true, "plans": len(p.Plans), "units": len(p.Units), "creatives": len(p.Creatives)})
}

func (d Deps) advertiserPull(c *gin.Context) {
	if !d.syncReady(c) {
		return
	}
	p, err := d.State.PullAdvertiser(c.Request.Context(), subjectID(c))
	if err != nil {
		Fail(c, 500, CodeInternal, "pull advertiser failed: "+err.Error())
		return
	}
	OK(c, p)
}

func (d Deps) mediaPush(c *gin.Context) {
	if !d.syncReady(c) {
		return
	}
	var p mysqlstore.SyncPayload
	if err := c.ShouldBindJSON(&p); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid sync payload")
		return
	}
	if err := d.State.PushMedia(c.Request.Context(), subjectID(c), p); err != nil {
		Fail(c, 500, CodeInternal, "sync media failed: "+err.Error())
		return
	}
	OK(c, gin.H{"synced": true, "slots": len(p.Slots)})
}

func (d Deps) mediaPull(c *gin.Context) {
	if !d.syncReady(c) {
		return
	}
	p, err := d.State.PullMedia(c.Request.Context(), subjectID(c))
	if err != nil {
		Fail(c, 500, CodeInternal, "pull media failed: "+err.Error())
		return
	}
	OK(c, p)
}

// openFeed C 端读取可投放结构：无需登录，只返回展示所需字段。
func (d Deps) openFeed(c *gin.Context) {
	if !d.syncReady(c) {
		return
	}
	feed, err := d.State.Feed(c.Request.Context())
	if err != nil {
		Fail(c, 500, CodeInternal, "load feed failed: "+err.Error())
		return
	}
	OK(c, feed)
}

func (d Deps) adminPush(c *gin.Context) {
	if !d.syncReady(c) {
		return
	}
	var p mysqlstore.SyncPayload
	if err := c.ShouldBindJSON(&p); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid sync payload")
		return
	}
	if err := d.State.PushAdmin(c.Request.Context(), p); err != nil {
		Fail(c, 500, CodeInternal, "sync admin failed: "+err.Error())
		return
	}
	OK(c, gin.H{"synced": true, "creatives": len(p.Creatives), "slots": len(p.Slots)})
}

func (d Deps) adminPull(c *gin.Context) {
	if !d.syncReady(c) {
		return
	}
	p, err := d.State.PullAdmin(c.Request.Context())
	if err != nil {
		Fail(c, 500, CodeInternal, "pull admin failed: "+err.Error())
		return
	}
	OK(c, p)
}
