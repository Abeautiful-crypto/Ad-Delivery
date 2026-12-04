package service

import (
	"context"
	"errors"

	"github.com/shopspring/decimal"
)

var ErrForbiddenDimension = errors.New("role cannot access this report dimension or data scope")

// 报表维度。
const (
	DimAdvertiser = "advertiser"
	DimMedia      = "media"
	DimCampaign   = "campaign"
	DimUnit       = "unit"
)

// ReportRow 是一个维度键下的聚合行。
type ReportRow struct {
	Dimension   string
	Key         int64
	Charge      decimal.Decimal
	MediaAmount decimal.Decimal
	Impressions int64
	Clicks      int64
	CTR         decimal.Decimal
}

// DimensionOwner 把流水中的 unitID 解析到指定维度的归属键。
type DimensionOwner func(ctx context.Context, dimension string, unitID int64) (int64, error)

// ReportService 多维报表：求和与流水一致；四端只能看自己维度的数据。
type ReportService struct {
	billing *BillingService
	owner   DimensionOwner
}

func NewReportService(billing *BillingService, owner DimensionOwner) *ReportService {
	return &ReportService{billing: billing, owner: owner}
}

// Query 按维度 + 归属键聚合消费流水。
// 权限（frontend/permission.md §2 / 铁律 10）：
//   - ADVERTISER 只能查 advertiser 维度且 key 必须是自己的账户；
//   - MEDIA 只能查 media 维度且 key 必须是自己的媒体；
//   - ADMIN 可查任意维度。
func (s *ReportService) Query(ctx context.Context, dimension string, key int64, role string, requesterID int64) ([]ReportRow, error) {
	allowed := role == "ADMIN" ||
		(role == "ADVERTISER" && dimension == DimAdvertiser && key == requesterID) ||
		(role == "MEDIA" && dimension == DimMedia && key == requesterID)
	if !allowed {
		return nil, ErrForbiddenDimension
	}

	agg := map[int64]*ReportRow{}
	for _, row := range s.billing.Rows(ctx) {
		ownerKey, err := s.owner(ctx, dimension, row.UnitID)
		if err != nil {
			continue // 与该维度无关的流水
		}
		if ownerKey != key {
			continue // 下钻过滤：只看请求的归属键
		}
		r, ok := agg[ownerKey]
		if !ok {
			r = &ReportRow{Dimension: dimension, Key: ownerKey}
			agg[ownerKey] = r
		}
		r.Charge = r.Charge.Add(row.Charge)
		r.MediaAmount = r.MediaAmount.Add(row.MediaAmount)
		switch row.EventType {
		case "IMPRESSION":
			r.Impressions++
		case "CLICK":
			r.Clicks++
		}
	}
	out := make([]ReportRow, 0, len(agg))
	for _, r := range agg {
		r.CTR = ComputeCTR(r.Clicks, r.Impressions)
		out = append(out, *r)
	}
	return out, nil
}

// ComputeROI 收益/消费；消费为 0 时返回 0，绝不出现 Inf/NaN。
func ComputeROI(gain, cost decimal.Decimal) decimal.Decimal {
	if cost.IsZero() {
		return decimal.Zero
	}
	return gain.DivRound(cost, 4)
}

// ComputeCTR 点击率；曝光为 0 时返回 0。
func ComputeCTR(clicks, impressions int64) decimal.Decimal {
	if impressions == 0 {
		return decimal.Zero
	}
	return decimal.NewFromInt(clicks).DivRound(decimal.NewFromInt(impressions), 4)
}
