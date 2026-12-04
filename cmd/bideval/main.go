// bideval 以 100 条固定请求跑竞价引擎，输出逐条 JSON，供 scripts/bid_eval.py 做可复现校验。
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/shopspring/decimal"
	"github.com/yunhesheng/ad-delivery/internal/engine"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

type elim struct {
	Unit   int64  `json:"unit"`
	Reason string `json:"reason"`
}

type record struct {
	Seq        int    `json:"seq"`
	Slot       int64  `json:"slot"`
	Outcome    string `json:"outcome"` // contract | adx | fallback
	WinnerUnit int64  `json:"winner_unit"`
	WinnerECPM string `json:"winner_ecpm"`
	Eliminated []elim `json:"eliminated"`
}

// lcg 是固定种子的线性同余伪随机数，保证评测集完全可复现（不依赖时间）。
func lcg(seed uint64) func() int {
	state := seed
	return func() int {
		state = state*6364136223846793005 + 1442695040888963407
		return int(state >> 33)
	}
}

func main() {
	cfg := engine.Config{
		PCTR:             d("0.0200"),
		PCVR:             d("0.1000"),
		PlatformFloor:    d("1.0000"),
		EnableFallback:   true,
		FallbackCreative: engine.Creative{ID: 999, Status: "LIVE", ObjectKey: "creatives/psa.png"},
	}

	slots := map[int64]engine.Slot{
		1: {ID: 1, Width: 640, Height: 360, Mode: "RTB", FloorPrice: d("2.0000")},
		2: {ID: 2, Width: 1080, Height: 1920, Mode: "RTB", FloorPrice: d("3.0000")},
		3: {ID: 3, Width: 640, Height: 360, Mode: "WATERFALL", FloorPrice: d("1.0000")},
	}

	cand1 := []engine.Candidate{
		{UnitID: 1, CampaignID: 11, AccountID: 1, BidType: "CPM", Bid: d("3.0000"), AccountStatus: "NORMAL", AccountBalance: d("500.0000"), Creatives: []engine.Creative{{ID: 101, Status: "LIVE", Width: 640, Height: 360, ObjectKey: "creatives/c1.png"}}},
		{UnitID: 2, CampaignID: 11, AccountID: 1, BidType: "CPC", Bid: d("2.0000"), AccountStatus: "NORMAL", AccountBalance: d("500.0000"), Creatives: []engine.Creative{{ID: 102, Status: "LIVE", Width: 640, Height: 360, ObjectKey: "creatives/c2.png"}}},
		{UnitID: 3, CampaignID: 12, AccountID: 2, BidType: "oCPX", Bid: d("2.5000"), AccountStatus: "NORMAL", AccountBalance: d("0.0000"), Creatives: []engine.Creative{{ID: 103, Status: "LIVE", Width: 640, Height: 360, ObjectKey: "creatives/c3.png"}}},
	}
	cand2 := []engine.Candidate{
		{UnitID: 4, CampaignID: 21, AccountID: 3, BidType: "CPM", Bid: d("8.0000"), AccountStatus: "NORMAL", AccountBalance: d("800.0000"), Targeting: engine.Targeting{Region: []string{"310000"}}, Creatives: []engine.Creative{{ID: 104, Status: "LIVE", Width: 1080, Height: 1920, ObjectKey: "creatives/c4.png"}}},
		{UnitID: 5, CampaignID: 21, AccountID: 3, BidType: "CPM", Bid: d("6.0000"), AccountStatus: "NORMAL", AccountBalance: d("800.0000"), Creatives: []engine.Creative{{ID: 105, Status: "LIVE", Width: 1080, Height: 1920, ObjectKey: "creatives/c5.png"}, {ID: 106, Status: "LIVE", Width: 640, Height: 360, ObjectKey: "creatives/c6.png"}}},
	}
	cand3 := []engine.Candidate{
		{UnitID: 10, CampaignID: 31, AccountID: 4, BidType: "CPM", Bid: d("4.0000"), AccountStatus: "NORMAL", AccountBalance: d("400.0000"), Creatives: []engine.Creative{{ID: 110, Status: "LIVE", Width: 640, Height: 360, ObjectKey: "creatives/c10.png"}}},
		{UnitID: 11, CampaignID: 31, AccountID: 4, BidType: "CPM", Bid: d("9.0000"), AccountStatus: "NORMAL", AccountBalance: d("400.0000"), Creatives: []engine.Creative{{ID: 111, Status: "LIVE", Width: 640, Height: 360, ObjectKey: "creatives/c11.png"}}},
	}
	cands := map[int64][]engine.Candidate{1: cand1, 2: cand2, 3: cand3}

	contracts := map[int64][]engine.ContractCandidate{
		1: {{ContractID: 77, UnitID: 900, Creative: engine.Creative{ID: 900, Status: "LIVE", Width: 640, Height: 360, ObjectKey: "creatives/contract.png"}, Available: true}},
		2: {{ContractID: 88, UnitID: 901, Creative: engine.Creative{ID: 901, Status: "LIVE", Width: 1080, Height: 1920, ObjectKey: "creatives/contract2.png"}, Available: false}},
		3: nil,
	}

	regions := []string{"310000", "310000", "310000", "110000"}
	times := []string{"12:00", "12:00", "02:00", "12:00"}
	devices := []string{"ios", "android"}
	networks := []string{"wifi", "4g"}

	next := lcg(42)
	enc := json.NewEncoder(os.Stdout)
	for i := 0; i < 100; i++ {
		slotID := int64(i%3 + 1)
		req := engine.BidRequest{
			SlotID:  slotID,
			Region:  regions[next()%len(regions)],
			Time:    times[next()%len(times)],
			Device:  devices[next()%len(devices)],
			Network: networks[next()%len(networks)],
		}
		rec := record{Seq: i, Slot: slotID, Eliminated: []elim{}}
		if slotID == 3 {
			byID := map[int64]engine.Candidate{}
			for _, c := range cand3 {
				byID[c.UnitID] = c
			}
			winner, eliminated := engine.WaterfallSelect(req, slots[3], []int64{10, 11}, byID, cfg)
			for _, e := range eliminated {
				rec.Eliminated = append(rec.Eliminated, elim{Unit: e.UnitID, Reason: string(e.Reason)})
			}
			if winner != nil {
				rec.Outcome = "adx"
				rec.WinnerUnit = winner.UnitID
				rec.WinnerECPM = winner.ECPM(cfg).String()
			} else {
				rec.Outcome = "fallback"
			}
		} else {
			res := engine.Run(req, slots[slotID], cands[slotID], contracts[slotID], cfg)
			for _, e := range res.Eliminated {
				rec.Eliminated = append(rec.Eliminated, elim{Unit: e.UnitID, Reason: string(e.Reason)})
			}
			switch {
			case res.Winner != nil && res.Winner.IsContract:
				rec.Outcome = "contract"
				rec.WinnerUnit = res.Winner.ContractID
			case res.Winner != nil:
				rec.Outcome = "adx"
				rec.WinnerUnit = res.Winner.UnitID
				rec.WinnerECPM = res.Winner.ECPM.String()
			default:
				rec.Outcome = "fallback"
			}
		}
		if err := enc.Encode(rec); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}
