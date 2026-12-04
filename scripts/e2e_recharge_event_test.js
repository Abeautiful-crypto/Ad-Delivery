// 充值 + 事件上报落库回归（playwright-cli）。
// 充值：POST /advertiser/accounts/recharge → recharge_record + balance
// 事件：C 端曝光 charge() → POST /open/events → consumption（request_id+event_type 幂等）
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  // ---------- 充值 ----------
  await page.goto("http://localhost:8081/advertiser/");
  await page.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await page.reload();
  await page.waitForTimeout(1800);
  out.balance_before = await page.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return Number(st.balance || 0);
  });

  await page.evaluate(() => openForm("charge"));
  await page.waitForTimeout(300);
  await page.fill("#modal-content input[name=amount]", "100");
  await page.locator("#form button[type=submit]").click();
  await page.waitForTimeout(1600);

  out.balance_after_local = await page.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return Number(st.balance || 0);
  });
  await page.reload();
  await page.waitForTimeout(1800);
  out.balance_after_reload = await page.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return Number(st.balance || 0);
  });

  // ---------- C 端事件 ----------
  const consumer = await page.context().newPage();
  await consumer.goto("http://localhost:8081/consumer/");
  await consumer.evaluate(() => {
    localStorage.removeItem("yunhesheng_ad_demo_v7");
    ST.slots = [{ id: "SL-C1", name: "C端Banner位", touch: "Banner", size: "640 × 100", floor: 10, mode: "竞价", status: "已通过" }];
    ST.plans = [{ id: "CP-C1", name: "C端测试计划", touch: "Banner", budget: 1000, start: 0, end: 24, goal: "品牌曝光", active: true }];
    ST.units = [{ id: "UN-C1", name: "C端测试单元", plan: "CP-C1", mode: "CPM", bid: 30, cap: 500, target: { ...ST.target } }];
    ST.creatives = [{ id: "CR-C1", name: "C端测试创意", unit: "UN-C1", size: "640 × 100", url: "https://example.com", material: "品牌海报", status: "已上线", image: null }];
    ST.balance = 1000; ST.account = "已认证"; ST.qual = "已通过"; ST.sdk = true; ST.mediaStatus = "已通过";
    ST.requests = []; ST.finance = []; ST.contracts = [];
    ST.traffic = 100;
    persist();
  });
  await consumer.evaluate(() => autoBoot());
  await consumer.waitForTimeout(3000);
  out.consumer_request = await consumer.evaluate(() => {
    const r = ST.requests.find(x => x.touch === "Banner");
    return r ? { id: r.id, winner: r.winner ? r.winner.name : null, impression: !!r.impression } : null;
  });
  await consumer.close();

  out.consoleErrors = errors;
  return out;
}
