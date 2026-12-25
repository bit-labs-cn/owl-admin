import assert from "node:assert/strict";
export async function checkMfa(page, dir) {
  const login = "**/api/v1/users/login";
  const verify = "**/api/v1/users/mfa/verify";
  const codes = [];
  const start = (route) =>
    route.fulfill({ json: { success: true, data: { mfaRequired: true, mfaTicket: "ui-fixture" } } });
  const finish = (route) => {
    const body = route.request().postDataJSON();
    codes.push(body.code);
    return route.fulfill({
      json:
        codes.length === 1
          ? { success: false, code: "MFA_CODE_INVALID", msg: "动态码或恢复码错误" }
          : {
              success: true,
              data: {
                tenantRequired: true,
                tenantTicket: "tenant-fixture",
                tenants: [{ name: "测试空间", code: "test" }],
              },
            },
    });
  };
  await page.route(login, start);
  await page.route(verify, finish);
  const size = page.viewportSize();
  try {
    await page.setViewportSize({ width: 900, height: 580 });
    await page.goto("http://localhost:8848/#/login", { waitUntil: "domcontentloaded", timeout: 45000 });
    await page.locator("form:visible input:visible").first().fill("qa-ui", { timeout: 30000 });
    await page.locator("input[type=password]:visible").fill("test-only");
    const trigger = page.locator(".login-submit-btn:visible");
    await trigger.click();
    const code = page.getByLabel("动态码", { exact: true });
    await code.waitFor({ timeout: 15000 });
    await page.evaluate(() => document.fonts.ready);
    for (const [width, height] of [
      [900, 580],
      [1440, 900],
      [375, 812],
      [320, 568],
    ]) {
      await page.setViewportSize({ width, height });
      assert.ok(
        await page
          .locator(".verify-page")
          .evaluate((el) => el.scrollWidth <= el.clientWidth && el.scrollHeight <= el.clientHeight + 1),
        "布局溢出 " + width,
      );
      await page.screenshot({ path: dir + "/mfa-" + width + ".png" });
    }
    await page.setViewportSize({ width: 900, height: 580 });
    await code.fill("1");
    await code.press("Enter");
    await page.getByText("请填写完整的 6 位动态码").waitFor();
    assert.equal(codes.length, 0);
    await code.fill("123 456");
    await code.press("Enter");
    await page.locator("#verify-error").getByText("动态码或恢复码错误").waitFor();
    assert.equal(await code.inputValue(), "");
    await page.getByRole("button", { name: "使用恢复码" }).click();
    await page.screenshot({ path: dir + "/recovery.png" });
    await page.getByRole("button", { name: "使用动态码验证" }).click();
    await page.getByRole("button", { name: "返回账号登录" }).click();
    await trigger.waitFor();
    await page.locator("input[type=password]:visible").fill("test-only");
    await trigger.click();
    await page.getByRole("button", { name: "使用恢复码" }).click();
    await page.getByLabel("恢复码", { exact: true }).fill("abcd-efgh");
    await page.getByRole("button", { name: "验证并登录" }).click();
    await page.getByText("测试空间", { exact: true }).waitFor();
    assert.deepEqual(codes, ["123456", "ABCD-EFGH"]);
  } finally {
    await page.unroute(login, start);
    await page.unroute(verify, finish);
    await page.setViewportSize(size);
  }
}

export async function run(test, dir) {
  const { chromium } = await import("playwright");
  const fs = await import("node:fs");
  const browser = await chromium.launch({ channel: "msedge", headless: true });
  try {
    fs.writeFileSync(dir + "/browser-version.txt", "Microsoft Edge " + browser.version() + "\n");
    const ctx = await browser.newContext({ locale: "zh-CN" });
    const page = await ctx.newPage();
    await page.screencast.start({ path: dir + "/mfa.webm", size: { width: 1440, height: 900 } });
    try {
      await test("双因素表单 · 模拟动态码、恢复码、返回和租户选择", async () => {
        try {
          await checkMfa(page, dir);
        } catch (e) {
          await page.screenshot({ path: dir + "/failure.png" });
          throw e;
        }
      });
    } finally {
      await page.screencast.stop();
    }
  } finally {
    await browser.close();
  }
}
