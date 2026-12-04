// C 端手机框布局回归：固定高度 + 内部滚动 + 移除自检卡片。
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

  out.layout = await page.evaluate(() => {
    const p = document.querySelector(".phone");
    return {
      phoneClientHeight: p ? p.clientHeight : 0,
      phoneScrollHeight: p ? p.scrollHeight : 0,
      overflowY: p ? getComputedStyle(p).overflowY : "",
      bodyScrollHeight: document.body.scrollHeight,
      viewportHeight: window.innerHeight,
      hasSelfCheckCard: document.body.innerText.includes("触点素材自检"),
    };
  });
  out.first_ad_visible = await page.evaluate(() => {
    const img = Array.from(document.querySelectorAll(".phone img")).find(i => i.getAttribute("src") && i.getAttribute("src").includes("/api/v1/open/assets/"));
    if (!img) return null;
    const r = img.getBoundingClientRect();
    return { src: img.getAttribute("src").slice(0, 40), loaded: img.complete && img.naturalWidth > 0, top: Math.round(r.top) };
  });
  out.consoleErrors = errors;
  return out;
}
