import { randomBytes } from "node:crypto";
import assert from "node:assert/strict";
import { setTimeout as pause } from "node:timers/promises";
import { request as q } from "./client.mjs";

const enabled = 1,
  disabled = 2;
const post = (p, data = {}) => q(p, "POST", data);
const put = (p, data) => q(p, "PUT", data);
const remove = (p) => q(p, "DELETE");
const reject = (p, data = {}, method = "POST") => q(p, method, data, true);
const name = () => "qa" + randomBytes(6).toString("hex");
const users = "users";
const password = () => randomBytes(18).toString("hex");

export async function extended(test, { create, lifecycle, find }) {
  const check = (label, fn) => test(label, () => lifecycle(test, fn));
  const person = async (clean) => {
    const username = name();
    const id = await create(
      clean,
      users,
      { username, password: password(), status: enabled },
      "username",
    );
    return { id, username };
  };
  await test("实时通知连接票据签发", async () => {
    assert.ok((await post("notify/my/stream-ticket")).ticket);
  });
  await check("测试客户端凭证轮换", async (clean) => {
    const key = name();
    const data = { name: key, client_type: "confidential", redirect_uris: ["http://127.0.0.1:8848/qa"] };
    const created = await post("oauth-clients", data);
    const path = "oauth-clients/" + created.client.id;
    clean.push([
      key,
      async () => {
        await remove(path);
        assert.ok(!(await find("oauth-clients", key, "name", "keyword")));
      },
    ]);
    const rotated = await post(path + "/reset-secret");
    assert.ok(
      created.client_secret && rotated.client_secret && created.client_secret !== rotated.client_secret,
    );
  });
  await check("租户创建、成员管理、管理员交接、委派和停启", async (clean) => {
    const owner = await person(clean);
    const successor = await person(clean);
    const manager = await person(clean);
    const code = name();
    const path = "tenants/" + code;
    const members = async () => (await q(path + "/users?page=1&pageSize=30")).list;
    const data = { name: code, code, status: enabled, adminUserId: owner.id };
    assert.ok(!(await find("tenants", code, "code")));
    await post("tenants", data);
    clean.push([
      "测试租户 " + code,
      async () => {
        await remove(path);
        assert.ok(!(await find("tenants", code, "code")));
      },
    ]);
    assert.equal((await q(path)).adminUserId, owner.id);
    await reject("tenants", data);
    await put(path, { name: code + "x", status: enabled });
    assert.equal((await q(path)).name, code + "x");
    await test("禁止移除唯一租户管理员", () => reject(path + "/users/" + owner.id, undefined, "DELETE"));
    await post(path + "/users", { userId: successor.id, status: enabled });
    assert.ok((await members()).some((m) => m.userId === successor.id && !m.isAdmin));
    await put(path + "/admin", { userId: successor.id });
    assert.deepEqual(
      (await members()).filter((m) => m.isAdmin).map((m) => m.userId),
      [successor.id],
    );
    await remove(path + "/users/" + owner.id);
    assert.ok(!(await members()).some((m) => m.userId === owner.id));
    const grant = "tenant-managers/" + manager.id;
    const lookup = () => find("tenant-managers", manager.username, "username");
    const rights = { tenantCodes: [code], status: enabled };
    await post("tenant-managers", { ...rights, userId: manager.id });
    clean.push([
      "代管授权 " + manager.username,
      async () => {
        await remove(grant + "?tenantCode=" + code);
        assert.ok(!(await lookup()));
      },
    ]);
    assert.deepEqual((await lookup()).tenantCodes, [code]);
    await put(grant, { ...rights, remark: code });
    assert.equal((await lookup()).remark, code);
    for (const status of [disabled, enabled]) {
      await put(grant + "/status", { tenantCode: code, status });
      assert.equal((await lookup()).status, status);
      await put(path + "/status", { status });
      assert.equal((await q(path)).status, status);
    }
  });
  await check("临时用户资料、角色与通知接收人数去重", async (clean) => {
    const { id } = await person(clean);
    const path = "users/" + id;
    await put(path + "/reset", { newPassword: password() });
    const avatar = "https://example.invalid/" + name() + ".png";
    await put(path + "/avatar", { avatar });
    assert.equal((await q(path)).avatar, avatar);
    const key = name();
    const group = await create(clean, "user-groups", {
      name: key,
      code: key,
      status: enabled,
      userIDs: [id],
    });
    const estimate = await post("notify/audience-estimate", { userIds: [id], groupIds: [group] });
    assert.equal(estimate.total, 1);
  });
  await check("单独测试条款发布、公开阅读、历史版本与不可编辑校验", async (clean) => {
    const key = name();
    const documentId = await create(clean, "legal/documents", { name: key, key, kind: "notice" });
    const doc = { documentId, version: "1.0", title: key, content: "QA " + key };
    await post("legal/versions", doc);
    const id = (await q("legal/versions?documentId=" + documentId)).list[0].id;
    await create(clean, "legal/scenes", {
      name: key,
      key,
      kind: "reader",
      items: [{ documentKey: key }],
    });
    await post("legal/versions/" + id + "/publish", { changeClass: "editorial" });
    const url = "legal/documents/" + key;
    for (const p of [url, url + "/versions/1.0"]) {
      const item = await q(p);
      assert.equal(item.content, doc.content);
      assert.equal(item.version, doc.version);
    }
    assert.equal((await q("legal/scenes/" + key)).documents[0].key, key);
    await reject("legal/versions/" + id, { ...doc, title: "changed" }, "PUT");
    await reject("legal/versions/" + id + "/publish", { changeClass: "editorial" });
    assert.equal((await q(url)).title, key);
  });
  await check("调度任务新增、修改、停启、手动执行和结果检查", async (clean) => {
    const http = 2,
      skipOverlap = 1,
      success = 3,
      pending = 1,
      running = 2;
    const key = name();
    const input = {
      name: key,
      cron: "0 0 0 1 1 *",
      timezone: "Asia/Shanghai",
      scriptType: http,
      scriptConfig: JSON.stringify({
        method: "GET",
        url: "http://127.0.0.1:8000/api/v1/setting/public",
      }),
      timeoutSeconds: 10,
      maxAttempts: 1,
      overlapPolicy: skipOverlap,
    };
    const job = await post("scheduler/jobs", input);
    assert.ok(job.id);
    const path = "scheduler/jobs/" + job.id;
    clean.push([
      "临时调度任务 " + key,
      async () => {
        await remove(path);
        assert.ok(!(await find("scheduler/jobs", key)));
      },
    ]);
    await put(path, { ...input, description: key });
    assert.equal((await q(path)).description, key);
    for (const status of [disabled, enabled]) {
      await put(path + "/status", { status });
      assert.equal((await q(path)).status, status);
    }
    await reject(path + "/trigger", { payload: "{" });
    const run = await post(path + "/trigger");
    assert.ok(run.id);
    const runPath = "scheduler/runs/" + run.id;
    let result;
    for (let i = 0; i < 40; i++) {
      result = await q(runPath);
      if (![pending, running].includes(result.status)) break;
      await pause(500);
    }
    assert.equal(result.status, success, "临时 HTTP 任务未成功，状态 " + result.status);
    await reject(runPath + "/cancel");
    await reject(runPath + "/retry");
  });
  for (const [label, p, data, method] of [
    ["拒绝无文件上传", "files/upload", {}],
    [
      "拒绝非安装包",
      "app-versions/upload",
      { file: { name: "qa.txt", mimeType: "text/plain", buffer: Buffer.from("qa") } },
    ],
    ["升级平台参数类型错误", "app/upgrade?apkType=invalid", undefined, "GET"],
    ["短信缺少手机号码", "sms/send", { templateCode: name() }],
    ["批量短信收件人为空", "sms/send/batch", { phones: [], templateCode: name() }],
    ["清理事件缺少目标", "events/cleanup", { olderThanDays: 20, targets: [] }],
    ["清理消费者天数超过上限", "events/consumers/cleanup", { idleDays: 366 }],
    ["执行记录保留天数超过上限", "scheduler/runs/cleanup", { olderThanDays: 3651 }],
    ["通知没有接收人", "notify/messages", { title: name(), content: "QA", channels: ["inapp"] }],
    ["内置管理员禁止更新头像", "users/me/avatar", { avatar: "bad" }, "PUT"],
    ["已读列表必须为数组", "notify/my/inbox/read", { ids: "invalid" }],
    ["内置管理员禁止修改个人资料", "users/me", {}, "PUT"],
    ["修改密码缺少必填字段", "users/me/password", {}, "PUT"],
    ["调度方法不存在", "scheduler/actions/" + name() + "/options", {}],
    ["待办完成列表为空", "notify/my/todos/done", { ids: [] }],
  ])
    await test(label, () => reject(p, data, method));
}
