// 合约跨端闭环（经数据库）：广告主发起 → 媒体确认 → 广告主看到执行中。
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  // 1. 广告主发起合约
  await page.goto("http://localhost:8081/advertiser/");
  await page.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await page.reload();
  await page.waitForTimeout(1800);
  await page.evaluate(() => openForm("contract"));
  await page.waitForTimeout(300);
  await page.fill("#modal-content input[name=limit]", "300");
  await page.locator("#form button[type=submit]").click();
  await page.waitForTimeout(1600);
  out.adv_created = await page.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return (st.contracts || []).map(c => c.id + "|" + c.limit + "|" + c.status);
  });

  // 2. 媒体端确认
  const media = await page.context().newPage();
  await media.goto("http://localhost:8081/media/");
  await media.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await media.reload();
  await media.waitForTimeout(1800);
  out.media_sees = await media.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return (st.contracts || []).map(c => c.id + "|" + c.status);
  });
  out.media_confirm = await media.evaluate(async () => {
    const c = (ST.contracts || []).find(x => x.status === "待媒体确认");
    if (!c) return "no-pending";
    confirmContract(c.id);
    await new Promise(r => setTimeout(r, 1200));
    const after = ST.contracts.find(x => x.id === c.id);
    return after ? after.status : "missing";
  });
  await media.close();

  // 3. 广告主刷新看到执行中
  await page.reload();
  await page.waitForTimeout(1800);
  out.adv_after = await page.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return (st.contracts || []).map(c => c.id + "|" + c.status);
  });

  out.consoleErrors = errors;
  return out;
}
