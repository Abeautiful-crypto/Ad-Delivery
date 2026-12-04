# -*- coding: utf-8 -*-
"""F5.3 竞价评测集：100 条固定请求跑引擎，两次运行必须逐条一致。"""
import json
import subprocess
import sys

REASONS = {
    "targeting_mismatch", "outside_schedule", "account_inactive",
    "insufficient_balance", "below_floor", "no_valid_creative",
    "size_mismatch", "daily_cap_reached", "media_blacklisted",
    "contract_exhausted",
}


def run_once():
    r = subprocess.run(
        ["go", "run", "./cmd/bideval"],
        capture_output=True, text=True, encoding="utf-8",
    )
    if r.returncode != 0:
        print(r.stderr, file=sys.stderr)
        sys.exit(1)
    return [json.loads(line) for line in r.stdout.strip().splitlines() if line.strip()]


def main():
    first = run_once()
    second = run_once()

    if len(first) != 100:
        print("FAIL: 期望 100 条请求，实际 %d" % len(first))
        sys.exit(1)
    if first != second:
        for a, b in zip(first, second):
            if a != b:
                print("FAIL: 第 %d 条两次运行结果不一致\n  run1=%s\n  run2=%s" % (a["seq"], a, b))
                break
        sys.exit(1)

    contract_wins = sum(1 for r in first if r["outcome"] == "contract")
    slot1 = sum(1 for r in first if r["slot"] == 1)
    if contract_wins != slot1 or slot1 == 0:
        print("FAIL: 合约优先比例错误 contract=%d slot1=%d" % (contract_wins, slot1))
        sys.exit(1)

    bad = [
        (r["seq"], e["reason"])
        for r in first + second
        for e in r["eliminated"]
        if e["reason"] not in REASONS
    ]
    if bad:
        print("FAIL: 淘汰原因超出枚举 %s" % bad[:5])
        sys.exit(1)

    outcomes = {}
    reasons = {}
    for r in first:
        outcomes[r["outcome"]] = outcomes.get(r["outcome"], 0) + 1
        for e in r["eliminated"]:
            reasons[e["reason"]] = reasons.get(e["reason"], 0) + 1

    print("bid_eval OK: 100 条请求，两次运行逐条一致")
    print("结果分布:", json.dumps(outcomes, ensure_ascii=False))
    print("淘汰原因分布:", json.dumps(reasons, ensure_ascii=False, sort_keys=True))
    print("合约优先: slot1 请求数=%d, 合约命中=%d (比例=%.2f)" % (slot1, contract_wins, contract_wins / len(first)))


if __name__ == "__main__":
    main()
