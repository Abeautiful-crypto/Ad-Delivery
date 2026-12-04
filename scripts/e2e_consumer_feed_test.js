// C 端从数据库拉投放结构并跑竞价（playwright-cli）。
// 前置：库里存在 ACTIVE 广告位 + 投放中计划 + 已上线创意（媒体端/广告主端已同步过）。
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  await page.goto("http://localhost:8081/consumer/");
  await page.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await page.reload();
  await page.waitForTimeout(3500);

  out.from_db = await page.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return {
      slots: (st.slots || []).map(s => s.id + "|" + s.touch + "|" + s.status),
      plans: (st.plans || []).length,
      units: (st.units || []).length,
      creatives: (st.creatives || []).map(c => c.id + "|" + c.status),
    };
  });

  out.bid_result = await page.evaluate(() => {
    const r = (ST.requests || []).find(x => x.touch === "Banner");
    return r ? { request: r.id, winner: r.winner ? r.winner.name : null, creative: r.creative ? r.creative.name : null, impression: !!r.impression } : null;
  });

  out.phone_has_ad = (await page.locator("main").innerText()).includes("C端测试创意") || (await page.locator("main").innerText()).includes("同步测试创意");

  // 点击广告产生 CLICK 事件
  out.click = await page.evaluate(() => {
    const r = (ST.requests || []).find(x => x.touch === "Banner" && x.winner);
    if (!r) return null;
    openLp(r.id);
    return { request: r.id, clicked: r.clicked };
  });
  await page.waitForTimeout(1200);

  out.consoleErrors = errors;
  return out;
}
