import { request as http } from "playwright";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
import { spawnSync } from "node:child_process";
import assert from "node:assert/strict";

export const user = process.env.OWL_USER || "admin";
export const password = process.env.OWL_PASSWORD || "123qwe";
if (!fs.existsSync(".device")) fs.writeFileSync(".device", randomUUID(), { flag: "wx" });
export const deviceId = fs.readFileSync(".device", "utf8").trim();
const base = "http://127.0.0.1:8000/api/v1/";
let token;
let session = await http.newContext({ baseURL: base, timeout: 15000 });
export const calls = [];
export async function closeSession() {
  try {
    if (token) await request("users/me/logout", "POST", {});
  } finally {
    await session.dispose();
  }
}
async function send(path, method, body) {
  const response = await session.fetch(path, {
    method,
    maxRedirects: 0,
    headers: token ? { Authorization: "Bearer " + token } : {},
    ...(Buffer.isBuffer(body?.file?.buffer) ? { multipart: body } : { data: body }),
  });
  calls.push([method, path.split("?")[0], response.status()]);
  return response;
}
export async function excel(path, body) {
  const response = await send(path, body ? "POST" : "GET", body);
  assert.equal(response.status(), 200);
  const bytes = await response.body();
  assert.ok(bytes.length > 500 && bytes.subarray(0, 2).toString() === "PK", "无效的 Excel 下载");
  return bytes;
}
export async function request(path, method = "GET", body, negative = false) {
  const response = await send(path, method, body);
  const result = await response.json().catch(() => {
    throw new Error(method + " " + path.split("?")[0] + " HTTP " + response.status() + " 返回非 JSON");
  });
  if (negative === "tenant") {
    assert.equal(response.status(), 200);
    assert.equal(result.success, false);
    assert.equal(result.code, "TENANT_REQUIRED");
    calls.at(-1).push(result.success, result.code, []);
    return;
  }
  assert.ok(
    (negative ? [200, 400, 422] : [200]).includes(response.status()) && result.success === !negative,
    method + " " + path + " HTTP " + response.status() + " " + result.code + " " + result.msg,
  );
  const trace = calls.at(-1);
  trace.push(result.success, result.code || "", Object.keys(body || {}));
  if (negative) {
    assert.ok(result.msg);
    assert.ok(!["TENANT_REQUIRED", "DATA_SCOPE_DENIED"].includes(result.code), "未到达字段校验");
  }
  return result.data;
}
export async function login() {
  const payload = { username: user, password, deviceId };
  let data = await request("users/login", "POST", payload);
  if (data.needCaptcha) {
    assert.equal(data.captchaType, "slide", "请使用支持的滑块测试环境");
    const puzzle = await request("captcha/generate", "POST", { type: "slide" });
    const answer = spawnSync("pwsh", ["-NoProfile", "-STA", "-File", "slide.ps1"], {
      input: JSON.stringify(puzzle) + "\n",
      encoding: "utf8",
      timeout: 180000,
    });
    assert.ok(
      answer.status === 0 && /^\d+$/.test(answer.stdout.trim()),
      "滑块未完成 " + (answer.stderr || "").slice(0, 180),
    );
    payload.captcha = { captchaId: puzzle.captchaId, x: Number(answer.stdout), y: puzzle.tileY };
    data = await request("users/login", "POST", payload);
  }
  if (data.mfaRequired && data.mfaTicket) {
    const input = spawnSync("pwsh", ["-NoProfile", "-STA", "-File", "mfa.ps1"], {
      encoding: "utf8", timeout: 240000,
    });
    assert.ok(input.status === 0 && /^\d{6}$/.test(input.stdout), "未完成本机双因素验证");
    data = await request("users/mfa/verify", "POST", { ticket: data.mfaTicket, code: input.stdout });
  }
  assert.ok(data.accessToken, "登录未完成，请检查验证码、MFA 或租户选择");
  token = data.accessToken;
  assert.equal((await request("users/me")).username, user);
}
export async function switchTenant(code) {
  const platform = session;
  session = await http.newContext({ baseURL: base, timeout: 15000 });
  const data = await request("users/me/switch-tenant", "POST", { tenantCode: code });
  assert.ok(data.accessToken);
  const tenantSession = session;
  session = platform;
  try {
    await request("users/me/logout", "POST", {});
  } finally {
    await platform.dispose();
    session = tenantSession;
  }
  token = data.accessToken;
  const current = await request("users/me/tenants");
  assert.equal(current.currentTenantId || "", code);
}
export async function postMissingChoice() {
  const response = await send("users/login/account", "POST", {});
  assert.equal(response.status(), 400);
  assert.equal(response.headers()["cache-control"], "no-store");
}
