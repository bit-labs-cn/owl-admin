import { request } from "playwright";
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
export const origin = "http://admin.bitlabs.test";
export const callback = "http://admin-api.bitlabs.test/oauth2/github/callback";
export async function githubApi(test, calls) {
  const c = await request.newContext({ baseURL: origin, timeout: 15000 });
  async function get(path) {
    const res = await c.get(path, { maxRedirects: 0 });
    calls.push(["GET", path.split("?")[0], res.status()]);
    return res;
  }
  try {
    await test("GitHub · 域名入口提供 GitHub 登录", async () => {
      const res = await get("/oauth2/providers");
      assert.equal(res.status(), 200);
      const data = await res.json();
      assert.ok(data.success && data.data.some((p) => p.provider === "github" && p.name));
    });
    await test("GitHub · 授权跳转和当前环境回调地址", async () => {
      const state = randomUUID();
      const res = await get("/oauth2/github/login?state=" + state);
      assert.equal(res.status(), 307);
      const u = new URL(res.headers().location);
      assert.equal(u.origin + u.pathname, "https://github.com/login/oauth/authorize");
      assert.ok(u.searchParams.get("state") === state && u.searchParams.has("client_id"));
      assert.ok(u.searchParams.get("redirect_uri") === callback, "GitHub 回调地址与测试环境不同");
    });
    await test("GitHub · 用户取消授权返回登录", async () => {
      const res = await get("/oauth2/github/callback?error=access_denied");
      const html = await res.text();
      assert.ok(
        res.status() === 200 && html.includes("window.close()") && html.includes("login?local=1"),
      );
    });
  } finally {
    await c.dispose();
  }
}
