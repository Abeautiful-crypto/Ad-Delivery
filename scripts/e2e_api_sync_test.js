// 原型提交动作 → 真实 API → MySQL 的端到端回归（playwright-cli）：
//   playwright-cli close
//   playwright-cli open http://localhost:8081/advertiser/
//   playwright-cli run-code --filename scripts/e2e_api_sync_test.js
//
// 覆盖：广告主新建计划、刷新后从库回读、媒体端注册广告位、后台创意审核。
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  // ---------- 1. 广告主端：拉库 + 新建计划 ----------
  await page.goto("http://localhost:8081/advertiser/");
  await page.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await page.reload();
  await page.waitForTimeout(1800);
  out.pull_plans = await page.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return { plans: (st.plans || []).map(p => p.id), account: st.account, qual: st.qual };
  });

  await page.evaluate(() => openForm("plan"));
  await page.waitForTimeout(300);
  await page.fill("#modal-content input[name=name]", "浏览器提交计划-API");
  await page.selectOption("#modal-content select[name=touch]", "Banner");
  await page.fill("#modal-content input[name=budget]", "1234");
  await page.fill("#modal-content input[name=start]", "0");
  await page.fill("#modal-content input[name=end]", "24");
  await page.selectOption("#modal-content select[name=goal]", "品牌曝光");
  await page.locator("#form button[type=submit]").click();
  await page.waitForTimeout(1500);
  await page.reload();
  await page.waitForTimeout(1800);
  out.plan_after_reload = await page.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    const p = (st.plans || []).find(x => x.name === "浏览器提交计划-API");
    return p ? { found: true, id: p.id, touch: p.touch, budget: String(p.budget) } : { found: false };
  });

  // ---------- 2. 媒体端：准入状态从库恢复 + 注册广告位 ----------
  const media = await page.context().newPage();
  await media.goto("http://localhost:8081/media/");
  await media.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await media.reload();
  await media.waitForTimeout(1800);
  out.media_state = await media.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return { mediaStatus: st.mediaStatus, sdk: st.sdk, slots: (st.slots || []).length };
  });
  await media.evaluate(() => openForm("slot"));
  await media.waitForTimeout(300);
  await media.fill("#modal-content input[name=name]", "API注册广告位");
  await media.selectOption("#modal-content select[name=touch]", "Banner");
  await media.selectOption("#modal-content select[name=size]", "640 × 100");
  await media.fill("#modal-content input[name=floor]", "12");
  await media.locator("#form button[type=submit]").click();
  await media.waitForTimeout(1500);
  out.media_slots_after = await media.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return (st.slots || []).map(s => s.name + "|" + s.id + "|" + s.status);
  });
  await media.close();

  // ---------- 3. 管理后台：创意审核结论落库 ----------
  const admin = await page.context().newPage();
  await admin.goto("http://localhost:8081/admin/");
  await admin.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await admin.reload();
  await admin.waitForTimeout(1800);
  out.admin_state = await admin.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return {
      mediaStatus: st.mediaStatus,
      mediaID: st.__mediaID || null,
      creatives: (st.creatives || []).map(c => c.id + "|" + c.status),
    };
  });
  const pending = await admin.evaluate(() => {
    go(2, 3);
    return new Promise(r => setTimeout(() => r((ST.creatives || []).map(c => c.id + "|" + c.status)), 300));
  });
  out.admin_creatives_page = pending;
  // 对待机审的测试创意走机审 → 人审
  const reviewed = await admin.evaluate(async () => {
    const c = (ST.creatives || []).find(x => x.id === "CR-ADMIN-TEST");
    if (!c) return "no-target";
    machineReview(c.id);
    await new Promise(r => setTimeout(r, 600));
    const mid = ST.creatives.find(x => x.id === "CR-ADMIN-TEST").status;
    if (mid === "待人工复核") humanReview(c.id, true);
    await new Promise(r => setTimeout(r, 1200));
    return ST.creatives.find(x => x.id === "CR-ADMIN-TEST").status;
  });
  out.admin_review_result = reviewed;
  await admin.close();

  out.consoleErrors = errors;
  return out;
}
