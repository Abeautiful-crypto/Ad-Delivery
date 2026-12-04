#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""广告投放与程序化变现项目 · 功能点闸门执行器

用法：
    python .agent/scripts/feature_gate.py --list
    python .agent/scripts/feature_gate.py --feature F3.5
    python .agent/scripts/feature_gate.py --feature F3.5 --dry-run
    python .agent/scripts/feature_gate.py --stage 3

退出码：0 = PASS，1 = FAIL，2 = 用法错误 / 功能点不存在

检查项（详见 .agent/general/feature-gate.md）：
    S1 前置功能点全部 PASS
    S2 涉及模块均有单测文件
    S3 交付文件（test_files / files）存在且非空
    S4 代码规范（gofmt / go vet，仅当仓库有 go.mod）
    S5 功能点命令全部退出码 0
    S8 证据落盘到 .agent/workflow/gate-records/<ID>.json

只依赖标准库。
"""
import argparse
import datetime
import glob
import json
import os
import shutil
import subprocess
import sys

try:
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
except Exception:
    pass

HERE = os.path.dirname(os.path.abspath(__file__))
AGENT = os.path.dirname(HERE)
ROOT = os.path.dirname(AGENT)
WF = os.path.join(AGENT, "workflow")
RECORDS = os.path.join(WF, "gate-records")
SPEC = os.path.join(WF, "features.json")

PASS, FAIL, SKIP, WARN = "PASS", "FAIL", "SKIP", "WARN"
MARK = {PASS: "[PASS]", FAIL: "[FAIL]", SKIP: "[SKIP]", WARN: "[WARN]"}


def load_spec():
    with open(SPEC, encoding="utf-8") as f:
        return json.load(f)


def load_features():
    return {f["id"]: f for f in load_spec()["features"]}


def record_path(fid):
    return os.path.join(RECORDS, fid + ".json")


def read_record(fid):
    p = record_path(fid)
    if not os.path.exists(p):
        return None
    try:
        with open(p, encoding="utf-8") as f:
            return json.load(f)
    except Exception:
        return None


def rel(p):
    return os.path.relpath(p, ROOT).replace("\\", "/")


def check_requires(feat, features):
    """S1：前置功能点必须全部 PASS"""
    reqs = feat.get("requires") or []
    if not reqs:
        return PASS, "无前置"
    bad = []
    for r in reqs:
        if r not in features:
            bad.append("%s(清单中不存在)" % r)
            continue
        rec = read_record(r)
        if not rec or rec.get("result") != PASS:
            bad.append(r)
    if bad:
        return FAIL, "未通过的前置：%s" % ", ".join(bad)
    return PASS, "前置 %s 均已通过" % ", ".join(reqs)


def check_module_tests(feat):
    """S2：modules 里的每个模块都必须有测试文件"""
    mods = feat.get("modules") or []
    if not mods:
        return SKIP, "本功能点无代码模块（文档型）"
    missing, empty = [], []
    for m in mods:
        d = os.path.join(ROOT, m)
        if not os.path.isdir(d):
            missing.append("%s(目录不存在)" % m)
            continue
        if m.startswith("web/"):
            pats = ["**/*.spec.ts", "**/*.test.ts", "**/*.spec.tsx"]
        else:
            pats = ["*_test.go", "**/*_test.go"]
        hits = []
        for p in pats:
            hits.extend(glob.glob(os.path.join(d, p), recursive=True))
        if not hits:
            missing.append("%s(无测试文件)" % m)
            continue
        if all(os.path.getsize(h) == 0 for h in hits):
            empty.append(m)
    if missing or empty:
        parts = []
        if missing:
            parts.append("缺测试：" + ", ".join(missing))
        if empty:
            parts.append("测试文件为空：" + ", ".join(empty))
        return FAIL, "；".join(parts)
    return PASS, "%d 个模块均有测试" % len(mods)


def check_files(feat):
    """S3：test_files / files 必须存在且非空"""
    items = (feat.get("test_files") or []) + (feat.get("files") or [])
    if not items:
        return SKIP, "未声明交付文件"
    missing, empty = [], []
    for p in items:
        full = os.path.join(ROOT, p)
        if not os.path.isfile(full):
            missing.append(p)
        elif os.path.getsize(full) == 0:
            empty.append(p)
    if missing or empty:
        parts = []
        if missing:
            parts.append("缺失：" + ", ".join(missing))
        if empty:
            parts.append("空文件：" + ", ".join(empty))
        return FAIL, "；".join(parts)
    return PASS, "%d 个文件齐备" % len(items)


def check_style(feat):
    """S4：gofmt / go vet（无 go.mod 时跳过）"""
    if feat.get("type") == "doc":
        return SKIP, "文档型功能点不适用"
    if not os.path.exists(os.path.join(ROOT, "go.mod")):
        return SKIP, "仓库尚无 go.mod（代码未创建）"
    problems = []
    if shutil.which("gofmt"):
        r = subprocess.run(["gofmt", "-l", "."], cwd=ROOT, capture_output=True, text=True)
        out = (r.stdout or "").strip()
        if out:
            problems.append("gofmt 未格式化：" + out.replace("\n", " "))
    if shutil.which("go"):
        r = subprocess.run(["go", "vet", "./..."], cwd=ROOT, capture_output=True, text=True)
        if r.returncode != 0:
            problems.append("go vet 失败：" + ((r.stderr or "").strip()[:200]))
    if problems:
        return FAIL, "；".join(problems)
    return PASS, "gofmt / go vet 通过"


def run_commands(feat, dry_run=False):
    """S5：执行 features.commands，全部退出码 0 才算通过"""
    cmds = feat.get("commands") or []
    if not cmds:
        return SKIP, "未配置命令", []

    details = []
    ok = True
    for c in cmds:
        argv = c.get("cmd") or []
        name = c.get("name") or " ".join(argv)
        if not argv:
            continue
        printable = " ".join(argv)
        if dry_run:
            details.append({"name": name, "cmd": printable, "exit": None, "note": "dry-run 未执行"})
            continue
        exe = argv[0]
        if shutil.which(exe) is None:
            ok = False
            details.append({"name": name, "cmd": printable, "exit": 127,
                            "note": "命令不可用：%s 未安装或不在 PATH" % exe})
            continue
        try:
            r = subprocess.run(argv, cwd=ROOT, capture_output=True, text=True, timeout=900)
        except subprocess.TimeoutExpired:
            ok = False
            details.append({"name": name, "cmd": printable, "exit": 124, "note": "超时(900s)"})
            continue
        except Exception as e:  # noqa: BLE001
            ok = False
            details.append({"name": name, "cmd": printable, "exit": 1, "note": "执行异常：%s" % e})
            continue
        out = ((r.stdout or "") + (r.stderr or "")).strip()
        # go test -run 无命中时退出码仍为 0，需单独判负
        if "no tests to run" in out or "no test files" in out:
            ok = False
            details.append({"name": name, "cmd": printable, "exit": r.returncode,
                            "note": "0 个测试被命中，视为 FAIL", "output": out[-400:]})
            continue
        if r.returncode != 0:
            ok = False
        details.append({"name": name, "cmd": printable, "exit": r.returncode,
                        "output": out[-400:] if out else ""})
    return (PASS if ok else FAIL), ("%d 条命令" % len(cmds)), details


def run_feature(feat, features, dry_run=False):
    checks, details = [], []
    order = [
        ("S1 前置功能点", lambda: check_requires(feat, features)),
        ("S2 模块单测", lambda: check_module_tests(feat)),
        ("S3 交付文件", lambda: check_files(feat)),
        ("S4 代码规范", lambda: check_style(feat)),
    ]
    for label, fn in order:
        status, note = fn()
        checks.append({"name": label, "status": status, "note": note})
        # 干跑时不被前置与文件缺失阻断，便于先看命令
        if status == FAIL and not dry_run:
            return checks, details, FAIL

    status, note, d = run_commands(feat, dry_run=dry_run)
    if dry_run and status == PASS:
        status, note = SKIP, "%s（干跑未执行）" % note
    checks.append({"name": "S5 功能点命令", "status": status, "note": note})
    details = d
    if status == FAIL and not dry_run:
        return checks, details, FAIL

    return checks, details, PASS


def write_record(feat, checks, details, result):
    os.makedirs(RECORDS, exist_ok=True)
    rec = {
        "feature": feat["id"],
        "title": feat["title"],
        "stage": feat["stage"],
        "type": feat["type"],
        "wbs": feat.get("wbs", []),
        "acceptance": feat.get("acceptance", []),
        "result": result,
        "at": datetime.datetime.now().astimezone().isoformat(timespec="seconds"),
        "checks": checks,
        "commands": details,
        "notes": "由 scripts/feature_gate.py 自动生成，禁止手改",
    }
    with open(record_path(feat["id"]), "w", encoding="utf-8") as f:
        json.dump(rec, f, ensure_ascii=False, indent=2)


def print_result(feat, checks, details, result, dry_run):
    print("=" * 66)
    print("%s  %s" % (feat["id"], feat["title"]))
    print("阶段 P%s | 类型 %s | WBS %s | AC %s" % (
        feat["stage"], feat["type"],
        "/".join(feat.get("wbs", [])) or "-",
        "/".join(feat.get("acceptance", [])) or "-"))
    print("-" * 66)
    for c in checks:
        print("%s %-16s %s" % (MARK[c["status"]], c["name"], c["note"]))
    if details:
        print("-" * 66)
        for d in details:
            ex = "-" if d.get("exit") is None else d["exit"]
            print("  · %-18s exit=%s  %s" % (d["name"], ex, d["cmd"]))
            if d.get("note"):
                print("    %s" % d["note"])
            if d.get("output"):
                first = d["output"].strip().splitlines()[:6]
                for line in first:
                    print("    | %s" % line[:150])
    print("-" * 66)
    if dry_run:
        print("干跑结束：未执行命令、未写证据。")
    else:
        print("结果：%s%s" % (result, "" if result == PASS else "  → 见 general/feature-gate.md §5 失败处理"))
    print("=" * 66)


def do_list(features):
    spec = load_spec()
    b = spec.get("baseline", {})
    print("项目：%s  |  基线：%s 周 / %s 人日 / %s 阶段 / %s 功能点 / 覆盖率门槛 %s%%" % (
        spec.get("project"), b.get("weeks"), b.get("person_days"), b.get("stages"),
        len(features), b.get("coverage_threshold")))
    print("-" * 92)
    print("%-6s %-4s %-6s %-30s %-10s %-8s %s" % ("ID", "阶段", "类型", "功能点", "WBS", "前置", "状态"))
    print("-" * 92)
    passed = 0
    for f in features.values():
        rec = read_record(f["id"])
        if rec and rec.get("result") == PASS:
            state = "已通过"
            passed += 1
        elif rec and rec.get("result") == FAIL:
            state = "闸门失败"
        else:
            state = "未开始"
        print("%-6s %-4s %-6s %-30s %-10s %-8s %s" % (
            f["id"], "P%s" % f["stage"], f["type"],
            f["title"][:28], "/".join(f.get("wbs", [])),
            "/".join(f.get("requires", [])) or "-", state))
    print("-" * 92)
    print("已通过 %d / %d" % (passed, len(features)))
    return 0


def main():
    ap = argparse.ArgumentParser(description="广告项目功能点闸门")
    ap.add_argument("--list", action="store_true", help="列出全部功能点与状态")
    ap.add_argument("--feature", help="跑单个功能点，如 F3.5")
    ap.add_argument("--stage", type=int, help="跑某阶段的全部功能点")
    ap.add_argument("--dry-run", action="store_true", help="只打印将执行的命令，不执行、不写证据")
    args = ap.parse_args()

    if not os.path.exists(SPEC):
        print("找不到 %s" % rel(SPEC))
        return 2
    features = load_features()

    if args.list:
        return do_list(features)

    if not args.feature and args.stage is None:
        ap.print_help()
        return 2

    targets = []
    if args.feature:
        if args.feature not in features:
            print("功能点不存在：%s（用 --list 查看）" % args.feature)
            return 2
        targets = [features[args.feature]]
    else:
        targets = [f for f in features.values() if f["stage"] == args.stage]
        if not targets:
            print("阶段 %s 没有功能点" % args.stage)
            return 2

    all_pass = True
    for feat in targets:
        checks, details, result = run_feature(feat, features, dry_run=args.dry_run)
        print_result(feat, checks, details, result, args.dry_run)
        if not args.dry_run:
            write_record(feat, checks, details, result)
        if result != PASS:
            all_pass = False
            if args.stage is not None and not args.dry_run:
                print("阶段 %s 在 %s 处中断：闸门失败不得继续下一功能点。" % (args.stage, feat["id"]))
                break

    return 0 if all_pass else 1


if __name__ == "__main__":
    sys.exit(main())
