// C 端：开屏期间锁滚动、导航吸底（playwright-cli）。
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("http://localhost:8081/consumer/");
  await page.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await page.reload();
  await page.waitForTimeout(2200);

  // ---------- 开屏阶段 ----------
  out.splash = await page.evaluate(() => {
    const p = document.querySelector(".phone");
    const nav = document.querySelector(".phone-nav");
    return {
      stage,
      hasSplashClass: p.classList.contains("splash-open"),
      overflowY: getComputedStyle(p).overflowY,
      scrollTopBefore: p.scrollTop,
      navVisible: !!(nav && nav.offsetParent !== null),
      navDisplay: nav ? getComputedStyle(nav).display : "",
    };
  });
  // 尝试滚动
  out.splash_after_scroll = await page.evaluate(() => {
    const p = document.querySelector(".phone");
    p.scrollTop = 500;
    window.scrollTo(0, 500);
    return { phoneScrollTop: p.scrollTop, windowScrollY: window.scrollY };
  });

  // ---------- 等开屏结束 ----------
  await page.evaluate(() => { if (stage === "splash") closeSplash(); });
  await page.waitForTimeout(600);

  out.feed = await page.evaluate(() => {
    const p = document.querySelector(".phone");
    return { stage, hasSplashClass: p.classList.contains("splash-open"), overflowY: getComputedStyle(p).overflowY };
  });

  // 滚到底，检查导航是否仍贴在手机框底部
  out.nav_sticky = await page.evaluate(() => {
    const p = document.querySelector(".phone");
    const nav = document.querySelector(".phone-nav");
    p.scrollTop = p.scrollHeight;
    const pr = p.getBoundingClientRect();
    const nr = nav.getBoundingClientRect();
    return {
      navVisible: nr.height > 0 && nr.top < pr.bottom && nr.bottom <= pr.bottom + 1,
      gapToPhoneBottom: Math.round(pr.bottom - nr.bottom),
      scrolled: p.scrollTop > 0,
      navText: nav.innerText.replace(/\s+/g, " ").trim(),
    };
  });

  out.consoleErrors = errors;
  return out;
}
