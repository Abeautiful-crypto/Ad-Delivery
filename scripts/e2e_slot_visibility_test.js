// 回归：广告位注册后不再丢失 + C 端各触点能出广告。
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  // ---------- 媒体端：拉取应看到全部广告位；编辑后不应删除其他广告位 ----------
  const media = await page.context().newPage();
  await media.goto("http://localhost:8081/media/");
  await media.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await media.reload();
  await media.waitForTimeout(1800);
  out.media_slots_before = await media.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return (st.slots || []).map(s => s.touch + "|" + s.size + "|" + s.status);
  });

  // 新增一条广告位（模拟用户注册），然后 push
  await media.evaluate(() => openForm("slot"));
  await media.waitForTimeout(300);
  await media.fill("#modal-content input[name=name]", "新增测试位");
  await media.selectOption("#modal-content select[name=touch]", "信息流");
  await media.selectOption("#modal-content select[name=size]", "750 × 360");
  await media.fill("#modal-content input[name=floor]", "8");
  await media.locator("#form button[type=submit]").click();
  await media.waitForTimeout(1600);
  out.media_slots_after = await media.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return (st.slots || []).map(s => s.touch + "|" + s.name);
  });
  await media.close();

  // ---------- C 端：四个触点竞价结果 ----------
  const consumer = await page.context().newPage();
  await consumer.goto("http://localhost:8081/consumer/");
  await consumer.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await consumer.reload();
  await consumer.waitForTimeout(4000);
  out.consumer_bids = await consumer.evaluate(() =>
    (ST.requests || []).map(r => r.touch + " → " + (r.creative ? r.creative.name : "空") + (r.creative && r.creative.pub ? "(兜底)" : "")));
  out.consumer_phone = (await consumer.locator("main").innerText()).slice(0, 200);
  await consumer.close();

  out.consoleErrors = errors;
  return out;
}
