package handler

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/yunhesheng/ad-delivery/internal/middleware"
	"github.com/yunhesheng/ad-delivery/internal/service"
)

// subjectID 从 JWT claim 读取账户 ID；请求体里的任何 ID 字段都不参与鉴权。
func subjectID(c *gin.Context) int64 {
	v, _ := c.Get(middleware.SubjectIDKey)
	id, _ := v.(int64)
	return id
}

func roleOf(c *gin.Context) string {
	v, _ := c.Get(middleware.RoleKey)
	role, _ := v.(string)
	return role
}

// rechargeAccount 广告主充值：写 recharge_record 并原子更新余额。
// 账户 ID 只取 JWT subject，请求体里的任何 account_id 都不参与。
func (d Deps) rechargeAccount(c *gin.Context) {
	if d.Accounts == nil {
		Fail(c, 501, CodeInternal, "account service requires DB_DRIVER=mysql")
		return
	}
	var uri struct {
		ID int64 `uri:"id"`
	}
	if err := c.ShouldBindUri(&uri); err != nil || uri.ID <= 0 {
		Fail(c, 400, CodeInvalidArgument, "invalid account id")
		return
	}
	if uri.ID != subjectID(c) {
		// 只能给自身上分，越权一律拒绝（铁律 10：权限只认 JWT）。
		Fail(c, 403, CodeForbidden, "cannot recharge another account")
		return
	}
	var req struct {
		Amount  string `json:"amount"`
		Channel string `json:"channel"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid recharge body")
		return
	}
	amount, err := decimal.NewFromString(req.Amount)
	if err != nil || !amount.IsPositive() {
		Fail(c, 400, CodeInvalidArgument, "amount must be a positive decimal string")
		return
	}
	acc, rec, err := d.Accounts.Recharge(c.Request.Context(), subjectID(c), amount, req.Channel)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	OK(c, gin.H{"account": acc, "record": rec})
}

// createCampaign 广告主创建计划。
func (d Deps) createCampaign(c *gin.Context) {
	if d.Campaigns == nil {
		Fail(c, 500, CodeInternal, "campaign service not configured")
		return
	}
	var req struct {
		Name   string `json:"name"`
		Budget string `json:"budget"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid campaign body")
		return
	}
	budget, err := decimal.NewFromString(req.Budget)
	if err != nil {
		Fail(c, 400, CodeInvalidArgument, "budget must be a decimal string")
		return
	}
	campaign, err := d.Campaigns.CreateCampaign(c.Request.Context(), subjectID(c), req.Name, budget)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	OK(c, campaign)
}

// getCampaign 归属校验：跨账户查询一律 404，不泄露资源存在性。
func (d Deps) getCampaign(c *gin.Context) {
	if d.Campaigns == nil {
		Fail(c, 500, CodeInternal, "campaign service not configured")
		return
	}
	var uri struct {
		ID int64 `uri:"id"`
	}
	if err := c.ShouldBindUri(&uri); err != nil || uri.ID <= 0 {
		Fail(c, 400, CodeInvalidArgument, "invalid campaign id")
		return
	}
	campaign, err := d.Campaigns.Get(c.Request.Context(), uri.ID)
	if err != nil {
		Fail(c, 404, CodeNotFound, "resource not found")
		return
	}
	if campaign.AdvertiserID != subjectID(c) {
		Fail(c, 404, CodeNotFound, "resource not found")
		return
	}
	OK(c, campaign)
}

// createContract 广告主发起合约；平台角色在此前已被 RBAC 挡下。
func (d Deps) createContract(c *gin.Context) {
	if d.Contracts == nil {
		Fail(c, 500, CodeInternal, "contract service not configured")
		return
	}
	var req struct {
		MediaID   int64 `json:"media_id"`
		SlotID    int64 `json:"slot_id"`
		LockCount int64 `json:"lock_count"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		Fail(c, 400, CodeInvalidArgument, "invalid contract body")
		return
	}
	contract, err := d.Contracts.Create(c.Request.Context(), roleOf(c), subjectID(c), req.MediaID, req.SlotID, req.LockCount)
	if err != nil {
		mapServiceError(c, err)
		return
	}
	OK(c, contract)
}

// confirmContract 媒体确认合约；广告主调用会被 RBAC 以 403 挡下，无状态变化。
func (d Deps) confirmContract(c *gin.Context) {
	if d.Contracts == nil {
		Fail(c, 500, CodeInternal, "contract service not configured")
		return
	}
	var uri struct {
		ID int64 `uri:"id"`
	}
	if err := c.ShouldBindUri(&uri); err != nil || uri.ID <= 0 {
		Fail(c, 400, CodeInvalidArgument, "invalid contract id")
		return
	}
	contract, err := d.Contracts.Confirm(c.Request.Context(), uri.ID, subjectID(c))
	if err != nil {
		mapServiceError(c, err)
		return
	}
	OK(c, contract)
}

// mapServiceError 把领域错误映射为统一错误码。
func mapServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrForbiddenRole), errors.Is(err, service.ErrForbiddenDimension):
		Fail(c, 403, CodeForbidden, "forbidden: no data changed")
	case errors.Is(err, service.ErrContractNotFound), errors.Is(err, service.ErrCampaignNotFound),
		errors.Is(err, service.ErrSlotNotFound):
		Fail(c, 404, CodeNotFound, "resource not found")
	case errors.Is(err, service.ErrInsufficientBalance), errors.Is(err, service.ErrInvalidLockCount),
		errors.Is(err, service.ErrInvalidSlotMode), errors.Is(err, service.ErrInvalidSlotSize),
		errors.Is(err, service.ErrNegativeFloor), errors.Is(err, service.ErrInvalidBidType),
		errors.Is(err, service.ErrInvalidDailyCap), errors.Is(err, service.ErrInvalidAmount):
		Fail(c, 400, CodeInvalidArgument, "invalid request: "+err.Error())
	case errors.Is(err, service.ErrContractExhausted):
		Fail(c, 400, CodeIllegalTransition, "contract lock count reached")
	case errors.Is(err, service.ErrInvalidRatio):
		Fail(c, 400, CodeInvalidArgument, "invalid share ratio")
	default:
		Fail(c, 400, CodeIllegalTransition, err.Error())
	}
}
