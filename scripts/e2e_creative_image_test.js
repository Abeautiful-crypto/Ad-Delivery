// 创意图片上传落库回归（playwright-cli）。
// 用真实文件上传 → 创意保存 → 库里 object_key 非空 → C 端 <img src> 指向 /api/v1/open/assets/*
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  // 1. 编辑已有创意「甘雨」，上传一张 640x100 图片
  await page.goto("http://localhost:8081/advertiser/");
  await page.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await page.reload();
  await page.waitForTimeout(1800);

  const targetId = await page.evaluate(() => {
    const c = (ST.creatives || []).find(x => x.name === "甘雨");
    return c ? c.id : null;
  });
  out.target_creative = targetId;
  if (!targetId) { out.error = "找不到甘雨创意"; return out; }

  await page.evaluate(id => openForm("creative", id), targetId);
  await page.waitForTimeout(400);
  await page.setInputFiles("#modal-content input[type=file]", "C:/Users/91526/AppData/Local/Temp/creative_upload.png");
  await page.waitForTimeout(400);
  out.preview_set = await page.evaluate(() => {
    const img = document.getElementById("prev-img");
    return !!(img && img.src && img.src.startsWith("data:image"));
  });
  await page.locator("#form button[type=submit]").click();
  await page.waitForTimeout(1800);

  out.after_submit = await page.evaluate(id => {
    const c = (ST.creatives || []).find(x => x.id === id);
    return c ? { object_key: c.object_key || "", image_url: c.image_url || "", image_is_http: (c.image || "").indexOf("/api/v1/open/assets/") === 0 } : null;
  }, targetId);

  // 2. 审核上线
  await page.evaluate(id => { machineReview(id); }, targetId);
  await page.waitForTimeout(700);
  await page.evaluate(id => { const c = ST.creatives.find(x => x.id === id); if (c && c.status === "待人工复核") humanReview(id, true); }, targetId);
  await page.waitForTimeout(1500);

  // 3. C 端：图片来自后端 URL
  const consumer = await page.context().newPage();
  await consumer.goto("http://localhost:8081/consumer/");
  await consumer.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await consumer.reload();
  await consumer.waitForTimeout(4000);
  out.consumer_bid = await consumer.evaluate(() => {
    const r = (ST.requests || []).find(x => x.touch === "Banner");
    return r && r.creative ? { name: r.creative.name, image_url: r.creative.image_url || "", is_fallback: !!r.creative.pub } : null;
  });
  out.consumer_img_srcs = await consumer.evaluate(() =>
    Array.from(document.querySelectorAll("img")).map(i => i.getAttribute("src")).filter(s => s && s.indexOf("/api/v1/open/assets/") === 0));
  const loaded = await consumer.evaluate(() =>
    Array.from(document.querySelectorAll("img")).filter(i => i.getAttribute("src") && i.getAttribute("src").indexOf("/api/v1/open/assets/") === 0 && i.complete && i.naturalWidth > 0).length);
  out.consumer_images_loaded = loaded;
  await consumer.close();

  out.consoleErrors = errors;
  return out;
}
