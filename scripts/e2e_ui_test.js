// 四端原型页面端到端回归（配合 playwright-cli 使用）：
//   playwright-cli close
//   playwright-cli open http://localhost:8081/media/
//   playwright-cli run-code --filename scripts/e2e_ui_test.js
//
// 覆盖：无浮条、媒体准入审核闭环（提交→后台收到→审核通过→媒体端已接入）、
//       广告主认证审核请求、弹窗按钮可用、跨端联动不串页码、控制台无报错。
// 前置：后端已启动（go run ./cmd/api，端口 8081）。
async page => {
  const out = {};
  const ctx = page.context();
  const errors = [];
  const watch = (p, tag) => {
    p.on("pageerror", e => errors.push(tag + " pageerror: " + e.message));
    p.on("console", m => { if (m.type() === "error") errors.push(tag + " console: " + m.text()); });
  };
  watch(page, "media");

  await page.goto("http://localhost:8081/media/");
  await page.evaluate(() => localStorage.clear());
  await page.reload();

  out.noFloatBar_media = (await page.locator(".proto-bar").count()) === 0;
  out.mediaNavOK = (await page.getByRole("button", { name: /流量接入/ }).count()) > 0;

  await page.getByRole("button", { name: /流量接入/ }).first().click();
  out.before_notConnected = !(await page.locator("main").innerText()).includes("已接入");
  await page.getByRole("button", { name: "接入 SDK" }).first().click();
  const afterSdk = await page.locator("main").innerText();
  out.afterRequest_pending = afterSdk.includes("待审核");
  out.afterRequest_notConnected = !afterSdk.includes("已接入");

  const admin = await ctx.newPage();
  watch(admin, "admin");
  await admin.goto("http://localhost:8081/admin/");
  await admin.getByRole("button", { name: /媒体管理/ }).first().click();
  const adminText = await admin.locator("main").innerText();
  out.admin_receivedPending = adminText.includes("待审核");
  out.admin_notStaleNotSubmitted = !adminText.includes("未提交");
  out.admin_noFakeConnected = !adminText.includes("已接入");
  out.admin_noFloatBar = (await admin.locator(".proto-bar").count()) === 0;
  const approve = admin.getByRole("button", { name: "核查并通过" }).first();
  out.admin_approveEnabled = await approve.isEnabled();
  await approve.click();
  const adminAfter = await admin.locator("main").innerText();
  out.admin_approved = adminAfter.includes("已通过");
  out.admin_connectedAfterApprove = adminAfter.includes("已接入");

  await page.waitForTimeout(400);
  out.media_stateApproved = await page.evaluate(() => ST.mediaStatus === "已通过" && sdkLabel() === "已接入");
  const mediaAfter = await page.locator("main").innerText();
  out.media_stayedOnAccessPage = mediaAfter.includes("流量接入");
  out.media_connectedAfterApprove = mediaAfter.includes("已接入");

  const adv = await ctx.newPage();
  watch(adv, "adv");
  await adv.goto("http://localhost:8081/advertiser/");
  out.adv_noFloatBar = (await adv.locator(".proto-bar").count()) === 0;
  await adv.getByRole("button", { name: /账户中心/ }).first().click();
  await adv.getByRole("button", { name: "提交企业认证" }).first().click();
  out.adv_dialogOpened = (await adv.locator("dialog[open]").count()) > 0;
  await adv.locator("#form button[type=submit]").click();
  out.adv_accountPending = (await adv.locator("main").innerText()).includes("待审核");

  await admin.getByRole("button", { name: /广告主管理/ }).first().click();
  out.admin_receivedAccountReview = (await admin.locator("main").innerText()).includes("待审核");

  const consumer = await ctx.newPage();
  watch(consumer, "consumer");
  await consumer.goto("http://localhost:8081/consumer/");
  out.consumer_noFloatBar = (await consumer.locator(".proto-bar").count()) === 0;
  out.consumer_phoneRendered = (await consumer.locator(".phone").count()) > 0;
  out.consumer_contentOK = (await consumer.locator("main").innerText()).length > 50;

  out.consoleErrors = errors;
  return out;
}
