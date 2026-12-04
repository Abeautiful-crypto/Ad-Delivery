// 跨端审核闭环（经数据库）：媒体端接入申请 → 后台审核 → 媒体端可见。
// 前置：数据库 media.status 已重置为 PENDING_SUBMIT（由调用方执行 SQL）。
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  const state = p => p.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return { mediaStatus: st.mediaStatus, sdk: st.sdk, label: typeof sdkLabel === "function" ? sdkLabel() : null };
  });

  // 1. 媒体端：库里是未提交 → 页面显示未接入 → 提交接入申请
  const media = await page.context().newPage();
  await media.goto("http://localhost:8081/media/");
  await media.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await media.reload();
  await media.waitForTimeout(1800);
  out.media_before = await state(media);

  await media.evaluate(() => connectSDK());
  await media.waitForTimeout(1600);
  out.media_after_apply = await state(media);

  // 2. 管理后台：看到待审核 → 核查并通过
  const admin = await page.context().newPage();
  await admin.goto("http://localhost:8081/admin/");
  await admin.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await admin.reload();
  await admin.waitForTimeout(1800);
  out.admin_before = await admin.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return { mediaStatus: st.mediaStatus, mediaID: st.__mediaID || null, canApprove: st.mediaStatus === "待审核" };
  });
  await admin.evaluate(() => approveMedia());
  await admin.waitForTimeout(1600);
  out.admin_after = await admin.evaluate(() => {
    const st = JSON.parse(localStorage.getItem("yunhesheng_ad_demo_v7") || "{}");
    return { mediaStatus: st.mediaStatus };
  });
  await admin.close();

  // 3. 媒体端刷新：状态来自数据库
  await media.reload();
  await media.waitForTimeout(1800);
  out.media_after_approve = await state(media);
  await media.close();

  out.consoleErrors = errors;
  return out;
}
