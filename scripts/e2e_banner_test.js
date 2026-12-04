// Banner 广告可见性回归（配合 playwright-cli）：
//   playwright-cli close
//   playwright-cli open http://localhost:8081/consumer/
//   playwright-cli run-code --filename scripts/e2e_banner_test.js
//
// 复现用户场景：三个计划/单元投放中、三个广告位已通过，但只给信息流单元上传了创意。
// 验证：① Banner 走公益兜底且卡片显示淘汰原因 ② 自检条提示缺 Banner 素材
//       ③ 点「补齐四触点素材」后 Banner 展示真实广告 ④ 控制台无报错。
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  await page.goto("http://localhost:8081/consumer/");
  await page.evaluate(() => {
    ST.slots = [
      { id: "SL-B", name: "Banner 广告位", touch: "Banner", size: "640 × 100", floor: 10, mode: "竞价", status: "已通过" },
      { id: "SL-F", name: "信息流广告", touch: "信息流", size: "750 × 360", floor: 10, mode: "竞价", status: "已通过" },
      { id: "SL-S", name: "开屏广告", touch: "开屏", size: "1080 × 1920", floor: 10, mode: "竞价", status: "已通过" },
    ];
    ST.plans = [
      { id: "CP-1", name: "终结的炽天使", touch: "开屏", budget: 1000, start: 0, end: 24, goal: "品牌曝光", active: true },
      { id: "CP-2", name: "春物", touch: "信息流", budget: 1000, start: 0, end: 24, goal: "品牌曝光", active: true },
      { id: "CP-3", name: "原神", touch: "Banner", budget: 1000, start: 0, end: 24, goal: "品牌曝光", active: true },
    ];
    ST.units = [
      { id: "UN-1", name: "克鲁鲁", plan: "CP-1", mode: "CPM", bid: 30, cap: 500, target: { ...ST.target } },
      { id: "UN-2", name: "团子", plan: "CP-2", mode: "CPM", bid: 33, cap: 500, target: { ...ST.target } },
      { id: "UN-3", name: "美女", plan: "CP-3", mode: "CPM", bid: 36, cap: 500, target: { ...ST.target } },
    ];
    ST.creatives = [
      { id: "CR-1", name: "粉毛", unit: "UN-2", size: "750 × 360", url: "https://brand.example/mao", material: "产品主图", image: null, status: "已上线" },
    ];
    ST.balance = 1000; ST.account = "已认证"; ST.qual = "已通过"; ST.frozen = false;
    ST.sdk = true; ST.mediaStatus = "已通过"; ST.adx = true; ST.blocked = false;
    ST.fallback = true; ST.traffic = 80; ST.floor = 5;
    ST.requests = []; ST.request = null; ST.finance = []; ST.contracts = [];
    persist();
  });
  await page.reload();
  await page.waitForTimeout(1300);

  const before = await page.evaluate(() => {
    const r = ST.requests.find(x => x.touch === "Banner");
    return {
      winner: r && r.winner ? r.winner.name : null,
      pub: !!(r && r.creative && r.creative.pub),
      material: r && r.creative ? r.creative.material : "",
      reasons: r ? r.candidates.map(c => c.reason) : [],
    };
  });
  out.before_noWinner = before.winner === null;
  out.before_isFallback = before.pub;
  out.before_showsReason = before.material.includes("公益兜底") && before.material.includes("无已上线创意");
  const toolsBefore = await page.locator("main").innerText();
  out.before_selfCheckMissingBanner = toolsBefore.includes("缺少") && toolsBefore.includes("Banner");
  out.before_feedHasRealAd = toolsBefore.includes("粉毛");
  out.before_reasonVisibleInDOM = toolsBefore.includes("公益兜底 ·");

  await page.getByRole("button", { name: "补齐四触点素材" }).click();
  await page.waitForTimeout(1600);

  const after = await page.evaluate(() => {
    const r = ST.requests.find(x => x.touch === "Banner");
    return {
      winner: r && r.winner ? r.winner.name : null,
      pub: !!(r && r.creative && r.creative.pub),
      creativeName: r && r.creative ? r.creative.name : "",
      creativeSize: r && r.creative ? r.creative.size : "",
    };
  });
  out.after_hasWinner = after.winner !== null;
  out.after_notFallback = !after.pub;
  out.after_bannerCreative = after.creativeName.includes("Banner") && after.creativeSize === "640 × 100";
  const toolsAfter = await page.locator("main").innerText();
  out.after_selfCheckAllReady = toolsAfter.includes("四触点素材齐全");
  out.after_bannerAdInDOM = toolsAfter.includes("Banner · 限时活动") && !toolsAfter.includes("公益兜底 ·");

  out.consoleErrors = errors;
  return out;
}
