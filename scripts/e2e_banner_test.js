// C 端横幅回归（配合 playwright-cli）：
//   playwright-cli close
//   playwright-cli open http://localhost:8081/consumer/
//   playwright-cli run-code --filename scripts/e2e_banner_test.js
//
// C 端数据以后端 feed 为准，所以这里验证真实链路：
// ① Banner 位有赢家、不是公益兜底 ② 素材走 /api/v1/open/assets 且真实加载
// ③ 手机框固定高度、内部可滚动 ④ 手机下方自检卡片已移除 ⑤ 控制台零报错。
async page => {
  const out = {};
  const errors = [];
  page.on("pageerror", e => errors.push("pageerror: " + e.message));
  page.on("console", m => { if (m.type() === "error") errors.push("console: " + m.text()); });

  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("http://localhost:8081/consumer/");
  await page.evaluate(() => localStorage.removeItem("yunhesheng_ad_demo_v7"));
  await page.reload();
  await page.waitForTimeout(4000);

  out.banner = await page.evaluate(() => {
    const r = (ST.requests || []).find(x => x.touch === "Banner");
    if (!r) return null;
    return {
      winner: r.winner ? r.winner.name : null,
      isFallback: !!(r.creative && r.creative.pub),
      creative: r.creative ? r.creative.name : null,
      image: r.creative ? (r.creative.image || r.creative.image_url || "") : "",
    };
  });
  out.banner_has_real_ad = !!(out.banner && out.banner.winner && !out.banner.isFallback);
  out.banner_image_from_api = !!(out.banner && out.banner.image.indexOf("/api/v1/open/assets/") === 0);

  out.images = await page.evaluate(() =>
    Array.from(document.querySelectorAll(".phone img"))
      .filter(i => (i.getAttribute("src") || "").indexOf("/api/v1/open/assets/") === 0)
      .map(i => ({ src: i.getAttribute("src"), loaded: i.complete && i.naturalWidth > 0 })));
  out.image_loaded = out.images.some(i => i.loaded);

  out.layout = await page.evaluate(() => {
    const p = document.querySelector(".phone");
    return {
      height: p ? p.clientHeight : 0,
      scrollable: p ? p.scrollHeight > p.clientHeight : false,
      bodyFitsViewport: document.body.scrollHeight <= window.innerHeight + 2,
    };
  });
  out.noSelfCheckCard = !(await page.locator("main").innerText()).includes("触点素材自检");

  out.consoleErrors = errors;
  return out;
}
