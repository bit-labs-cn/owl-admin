import { user as account, password } from "./client.mjs";
import { chromium } from "playwright";
import assert from "node:assert/strict";
import fs from "node:fs";
import { origin, callback } from "./github-api.mjs";

export async function run(test, dir) {
  const browser = await chromium.launch({ channel: "msedge", headless: false });
  const size = { width: 1440, height: 900 };
  const ctx = await browser.newContext({ viewport: size, locale: "zh-CN" });
  fs.writeFileSync(dir + "/browser-version.txt", "Microsoft Edge " + browser.version() + "\n");
  const page = await ctx.newPage();
  page.setDefaultTimeout(20000);
  const status = (s) => {
    fs.appendFileSync(dir + "/github.log", new Date().toISOString() + " " + s + "\n");
    console.log(s);
  };
  const btn = (t) => page.getByRole("button", { name: t, exact: true });
  const enter = async () => {
    await page.goto(origin + "/#/login", { waitUntil: "domcontentloaded", timeout: 60000 });
    await page.locator(".oauth-login__btn--github").waitFor({ timeout: 45000 });
  };
  const autoBind = !!process.env.OWL_GITHUB_BIND && process.env.OWL_GITHUB_BIND === account;
  let first;
  async function cycle(round) {
    let visited = false,
      returned = false,
      pending = false,
      bound = false;
    const watch = (r) => {
      const u = new URL(r.url());
      if (u.origin === "https://github.com" && r.request().isNavigationRequest() && !visited) {
        visited = true;
        status("已到 GitHub，等待本人授权");
      }
      if (u.origin + u.pathname === callback) {
        returned = r.status() === 200;
        status("收到 GitHub 回调 HTTP " + r.status());
      }
      if (u.origin !== origin && u.origin !== new URL(callback).origin) return;
      if (u.pathname.startsWith("/api/v1/oauth/pending/") && r.request().method() === "GET") {
        pending = true;
        status(autoBind ? "已进入关联页，准备验证指定账号" : "已进入关联页，等待本人在 Owl 完成绑定");
      }
      if (u.pathname === "/api/v1/oauth/pending/bind" && r.request().method() === "POST")
        void r
          .json()
          .then((x) => {
            bound = x.success === true;
            status(bound ? "绑定接口成功" : "绑定未完成，请查看页面提示");
          })
          .catch(() => {});
    };
    ctx.on("response", watch);
    try {
      const me = page
        .waitForResponse(
          async (r) => {
            const u = new URL(r.url());
            if (
              !returned ||
              ![origin, new URL(callback).origin].includes(u.origin) ||
              u.pathname !== "/api/v1/users/me" ||
              r.request().method() !== "GET" ||
              !r.ok()
            )
              return false;
            try {
              const x = await r.json();
              return !!(x.success && x.data?.username);
            } catch {
              return false;
            }
          },
          { timeout: 600000 },
        )
        .catch(() => null);
      status("第" + round + "次 GitHub 授权开始");
      await page.locator(".oauth-login__btn--github").click();
      if (round === 1 && autoBind) {
        const form = btn("密码绑定");
        const target = await Promise.race([
          form
            .waitFor({ timeout: 600000 })
            .then(() => true)
            .catch(() => false),
          me.then(() => false),
        ]);
        if (target) {
          assert.ok(
            visited && returned && pending && new URL(page.url()).origin === origin,
            "未确认真实回调",
          );
          await page
            .getByText(/已完成 GitHub 授权/)
            .first()
            .waitFor();
          await form.click();
          await page.getByPlaceholder("请输入已有账号的用户名、邮箱或手机号").fill(account);
          const secret = page.getByPlaceholder("请输入已有账号的登录密码");
          assert.equal(await secret.getAttribute("type"), "password");
          await secret.fill(password).catch(() => {
            throw new Error("无法填写绑定密码");
          });
          const sent = page.waitForResponse(
            (r) =>
              new URL(r.url()).pathname === "/api/v1/oauth/pending/bind" &&
              r.request().method() === "POST",
          );
          await btn("验证并绑定账号").click();
          const result = await (await sent).json();
          assert.ok(
            result.success,
            "绑定失败 " + (/^[A-Z_]{2,50}$/.test(result.code) ? result.code : "请查看业务提示"),
          );
          bound = true;
        }
      }
      const response = await me;
      assert.ok(response, "未观察到授权后成功获取当前用户");
      const user = (await response.json()).data;
      if (autoBind) assert.ok(user.username === account, "当前用户与指定测试账号不一致");
      await page
        .locator(".el-dropdown-link:visible")
        .filter({ has: page.locator("img") })
        .first()
        .waitFor({ timeout: 60000 });
      assert.ok(visited && returned, "授权跳转或回调未完成");
      if (round === 1) {
        if (pending) assert.ok(bound, "未确认真实绑定成功");
        status(pending ? "已核对绑定及后台登录" : "该账号已有关联，首次登录直接进入后台");
        first = user.id || user.username;
      } else {
        assert.ok(!pending, "再次登录不应重复要求绑定");
        assert.ok((user.id || user.username) === first, "两次登录用户不一致");
        status("再次登录同一用户，无需重复绑定");
      }
    } finally {
      ctx.off("response", watch);
    }
  }
  async function logout() {
    await page
      .locator(".el-dropdown-link:visible")
      .filter({ has: page.locator("img") })
      .first()
      .click();
    await page.locator(".account-menu:visible button.row").last().click();
    await btn("退出所选账号").click();
    await page.locator(".login-submit-btn:visible").waitFor();
  }
  try {
    await page.screencast.start({ path: dir + "/github.webm", size });
    try {
      await test("GitHub · 模拟待关联表单，验证码、短密码、新建确认", async () => {
        const path = "**/api/v1/oauth/pending/**";
        let writes = 0;
        const fixture = async (route) => {
          if (route.request().method() !== "GET") {
            writes++;
            return route.abort();
          }
          return route.fulfill({
            json: {
              success: true,
              data: { provider: "github", providerName: "GitHub", nickname: "QA Fixture" },
            },
          });
        };
        await page.route(path, fixture);
        try {
          await page.goto(origin + "/#/oauth-callback?pending_token=qa-ui-fixture", {
            waitUntil: "domcontentloaded",
            timeout: 60000,
          });
          await btn("验证码绑定").click({ timeout: 45000 });
          await btn("验证并绑定账号").click();
          await page.getByText("请输入账号信息", { exact: true }).first().waitFor();
          await btn("密码绑定").click();
          await page.getByPlaceholder("请输入已有账号的用户名、邮箱或手机号").fill("qa-fixture");
          await page.getByPlaceholder("请输入已有账号的登录密码").fill("abc");
          await btn("验证并绑定账号").click();
          await page.getByText("请输入至少 6 位登录密码", { exact: true }).first().waitFor();
          await btn("不绑定，创建新账号").click();
          const create = btn("确认创建新账号并登录");
          assert.ok(await create.isDisabled());
          await page.getByText("我确认不绑定已有账号，直接创建新账号并登录").click();
          assert.ok(await create.isEnabled());
          assert.equal(writes, 0);
        } finally {
          await page.unroute(path, fixture);
        }
      });
      if (!(await test("GitHub · 真实站点登录入口", enter))) return;
      if (!(await test("GitHub · 真实授权回调及首次进入后台", () => cycle(1)))) return;
      if (!(await test("GitHub · 退出 Owl 并返回登录页", logout))) return;
      if (!(await test("GitHub · 再次授权直登同一账号", () => cycle(2)))) return;
      await test("GitHub · 退出本轮登录", logout);
    } finally {
      await page.screencast.stop();
    }
  } finally {
    await browser.close();
  }
}
