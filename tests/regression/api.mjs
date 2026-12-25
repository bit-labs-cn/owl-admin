import { extended } from "./extended.mjs";
import { spawnSync } from "node:child_process";
import { postMissingChoice, login, excel, request as q, switchTenant } from "./client.mjs";
import assert from "node:assert/strict";
import { randomBytes } from "node:crypto";
const android = 2,
  inactive = 0;
const enabled = 1,
  disabled = 2,
  selfOnly = 5;
const tag = () => "qa" + randomBytes(6).toString("hex");
const post = (path, data = {}) => q(path, "POST", data);
const put = (path, data) => q(path, "PUT", data);
const del = (path) => q(path, "DELETE");
const bad = (path, body = {}, method = "POST") => q(path, method, body, true);
const rows = (d) => d?.list ?? d ?? [];
export async function find(path, name, field = "name", query = field) {
  const data = await q(path + "?page=1&pageSize=100&" + query + "=" + encodeURIComponent(name));
  return rows(data).find((item) => item[field] === name);
}
async function lifecycle(test, body) {
  const clean = [];
  try {
    await body(clean);
  } finally {
    for (const [label, fn] of clean.reverse()) await test("清理并复查 " + label, fn);
  }
}
async function create(clean, path, data, field = "name", query = field) {
  const key = data[field];
  assert.ok(key && !(await find(path, key, field, query)));
  await post(path, data);
  let id;
  clean.push([
    path + " " + key,
    async () => {
      id ||= (await find(path, key, field, query))?.id;
      assert.ok(id, "无法定位新增记录 " + key);
      await del(path + "/" + id);
      assert.ok(!(await find(path, key, field, query)));
    },
  ]);
  const record = await find(path, key, field, query);
  assert.ok(record?.id, "新增后未找到 " + key);
  id = record.id;
  return id;
}
export async function api(test) {
  await test("公开配置", async () => assert.ok(await q("setting/public")));
  await test("账号选择未提供选项时拒绝登录", () => postMissingChoice());
  await test("登录账号列表", async () => assert.ok(Array.isArray(await q("users/login/accounts"))));
  for (const path of ["users/login/send-code", "users/password/send-code"]) {
    await test("缺少图形验证不发送验证码 " + path, async () => {
      const data = await post(path, {});
      assert.equal(data.needCaptcha, true);
    });
  }
  for (const path of [
    "users/login/code",
    "users/tenant/select",
    "users/password/verify-code",
    "users/password/reset",
    "users/mfa/verify",
  ]) {
    await test("空表单拒绝 " + path, () => bad(path));
  }
  await test("未登录状态退出保持幂等", () => post("users/logout"));
  if (!(await test("登录并核对当前用户", login))) return;
  for (const p of [
    "tenants",
    "tenant-managers",
    "tenant-managers/options",
    "setting",
    "users/me/menus",
    "users/me/permissions",
    "events/workbench",
    "events/outbox",
    "events/inbox",
    "scheduler/jobs",
    "scheduler/actions",
    "scheduler/stats",
    "scheduler/runs",
    "tools/server",
    "api",
    "menus",
    "dict",
    "app-versions",
  ]) {
    await test("平台 GET " + p, async () => assert.ok(await q(p)));
  }
  await test("全局模式提示选择租户", () => q("roles", "GET", undefined, "tenant"));
  await test("空配置拒绝保存", () => bad("setting", { values: [] }, "PUT"));
  let tenant;
  if (
    !(await test("进入平台租户并核对当前租户", async () => {
      tenant = (await q("users/me/tenants")).tenants.find((t) => t.isPlatform);
      assert.ok(tenant?.code);
      await switchTenant(tenant.code);
    }))
  )
    return;
  const scope = "?tenant=" + encodeURIComponent(tenant.code);
  await test("租户注册发送验证码之前要求拼图", async () =>
    assert.equal((await post("users/register/send-code" + scope, {})).needCaptcha, true));
  await test("租户注册拒绝空表单", () => bad("users/register" + scope));
  for (const p of [
    "users/me/menus",
    "users/me/permissions",
    "users/me/identities",
    "users/me/authorizations",
    "users/me/login-logs",
    "users/me/sessions",
    "users/options",
    "users/sources",
    "users",
    "roles",
    "roles-options",
    "user-groups",
    "user-groups-options",
    "position",
    "position-options",
    "dept",
    "menus/assignable",
    "legal/status",
    "legal/documents",
    "legal/document-options",
    "legal/scenes",
    "legal/scene-options",
    "legal/events",
    "oauth-clients",
    "oauth-grants",
    "sso-sessions",
    "tenants/" + tenant.code,
    "tenants/" + tenant.code + "/users",
  ]) {
    await test("租户 GET " + p, async () => {
      const data = await q(p);
      if (
        [
          "users",
          "roles",
          "user-groups",
          "position",
          "legal/documents",
          "legal/scenes",
          "legal/events",
          "oauth-clients",
          "oauth-grants",
        ].includes(p)
      )
        assert.ok(data && "list" in data && (data.list === null || Array.isArray(data.list)));
      else if (!p.endsWith("-options")) assert.ok(data !== undefined);
    });
  }
  for (const p of ["sms/dashboard", "sms/providers/types"])
    await test("租户 GET " + p, async () => assert.ok(await q(p)));
  for (const p of ["providers", "channels", "templates", "messages"])
    await test("短信分页 " + p, async () =>
      assert.ok(await post("sms/" + p + "/list", { page: 1, pageSize: 5 })),
    );
  for (const p of "my/inbox my/counts my/announcements messages templates types announcements deliveries schedules channel-capabilities type-options recipient-options audience-options".split(
    " ",
  )) {
    await test("通知 GET " + p, async () => {
      await q("notify/" + p);
    });
  }
  for (const p of ["areas/all", "monitor/operation-logs", "monitor/login-logs"])
    await test("POST " + p, async () => assert.ok(await post(p, { page: 1, pageSize: 5 })));
  await test("字典详情与按类型读取", async () => {
    const item = rows(await q("dict"))[0];
    assert.equal((await q("dict/" + item.id)).type, item.type);
    await q("dict/" + item.id + "/item");
    await q("dict/types/" + encodeURIComponent(item.type) + "/items");
  });
  for (const p of [
    "roles",
    "dept",
    "users",
    "position",
    "user-groups",
    "app-versions",
    "legal/documents",
    "legal/scenes",
    "legal/versions",
    "oauth-clients",
    "scheduler/jobs",
    "tools/passwords",
    "tools/password-hashes",
    "users/batch-delete",
  ])
    await test("拒绝空表单 " + p, () => bad(p));
  for (const [p, body] of [
    ["roles", { name: tag(), code: "a b" }],
    ["users", { username: tag(), password: "abc" }],
    ["position", { name: tag(), status: 99 }],
    ["dept", { name: "x".repeat(65) }],
    ["user-groups", { name: tag(), code: "!" }],
    ["scheduler/cron/preview", { cron: "invalid" }],
    ["tools/passwords", { length: 7, count: 1, lower: true }],
  ])
    await test("拒绝非法字段 " + p, () => bad(p, body));
  for (const p of ["users/batch-status", "users/batch-dept", "users/batch-roles"])
    await test("拒绝空批次 " + p, () => bad(p, { ids: [] }, "PUT"));
  await test("拒绝错误的导入文件类型", async () => {
    await bad("users/import", {
      file: { name: "qa.txt", mimeType: "text/plain", buffer: Buffer.from("qa") },
    });
  });
  await test("拒绝空白导入错误导出", () => bad("users/import-errors/export", { errors: [] }));
  await test("拒绝非法版本号", () =>
    bad("app-versions", {
      version: "abc",
      versionName: "invalid",
      apkUrl: "https://example.invalid/app.apk",
      apkType: android,
      status: inactive,
    }));
  await test("定时预览数量上限", () =>
    bad("scheduler/cron/preview", { cron: "0 0 8 * * *", count: 21 }));
  await test("密码工具长度与数量", async () => {
    const d = await post("tools/passwords", {
      length: 16,
      count: 2,
      upper: true,
      lower: true,
      digit: true,
    });
    assert.ok(d.passwords.length === 2 && d.passwords.every((x) => x.length === 16));
  });
  await test("定时预览三次", async () =>
    assert.equal(
      (await post("scheduler/cron/preview", { cron: "0 0 8 * * *", count: 3 })).times.length,
      3,
    ));
  for (const path of ["dept", "roles", "position", "user-groups"]) {
    await test(path + " 新增、修改、状态与查询", () =>
      lifecycle(test, async (clean) => {
        const name = tag(),
          data = { name, status: enabled, code: name };
        const id = await create(clean, path, data);
        const endpoint = path + "/" + id;
        const updated = name + "x";
        await put(endpoint, { ...data, id, name: updated });
        assert.equal((await find(path, updated))?.id, id);
        if (path !== "dept") {
          for (const status of [disabled, enabled]) {
            await put(endpoint + "/status", { id, status });
            assert.equal((await find(path, updated)).status, status);
          }
        }
        await put(endpoint, { ...data, id });
        assert.equal((await find(path, name))?.id, id);
      }),
    );
  }
  await test("部门、用户、角色、用户组关联与批量变更", () =>
    lifecycle(test, async (clean) => {
      const name = tag(),
        data = { name, code: name, status: enabled };
      const dept = await create(clean, "dept", data);
      const role = await create(clean, "roles", data);
      const id = await create(
        clean,
        "users",
        { username: name, password: randomBytes(18).toString("hex"), status: enabled },
        "username",
      );
      const group = await create(clean, "user-groups", data);
      await put("users/" + id, { username: name, nickName: name + "X", id, status: enabled });
      for (const status of [disabled, enabled]) {
        await put("users/" + id + "/status", { id, status });
        assert.equal((await q("users/" + id)).status, status);
      }
      const ids = [id];
      await put("users/batch-dept", { ids, parentId: dept });
      assert.ok(rows(await q("dept/" + dept + "/users")).some((x) => x.id === id));
      await post("users/" + id + "/roles", { userID: id, roleIDs: [role] });
      assert.ok(rows(await q("roles/" + role + "/users")).some((x) => x.id === id));
      await q("users/" + id + "/roles");
      await q("users/" + id + "/identities");
      await put("roles/" + role + "/data-scope", { dataScope: selfOnly });
      assert.equal((await q("roles/" + role)).dataScope, selfOnly);
      await put("roles/" + role + "/menus", { roleID: role, menuIds: [] });
      assert.equal(((await q("roles/" + role + "/menu-ids")) || []).length, 0);
      await put("user-groups/" + group + "/users", { groupID: group, userIDs: ids });
      assert.ok((await q("user-groups/" + group + "/user-ids")).map(String).includes(String(id)));
      await q("user-groups/" + group + "/users");
      for (const status of [disabled, enabled]) {
        await put("users/batch-status", { ids, status });
        assert.equal((await q("users/" + id)).status, status);
      }
      await put("users/batch-roles", { ids, roleIDs: [] });
      await put("users/batch-dept", { ids, parentId: "" });
    }));
  await test("条款草稿、版本和展示场景", () =>
    lifecycle(test, async (clean) => {
      const name = tag();
      const documentId = await create(clean, "legal/documents", { name, key: name, kind: "contract" });
      const version = { documentId, version: "1.0", title: name, content: "QA draft" };
      await post("legal/versions", version);
      const list = async () => rows(await q("legal/versions?documentId=" + documentId));
      const id = (await list())[0].id;
      clean.push([
        "草稿版本",
        async () => {
          await del("legal/versions/" + id);
          assert.equal((await list()).length, 0);
        },
      ]);
      await put("legal/versions/" + id, { ...version, id, title: name + "x" });
      assert.equal((await list())[0].title, name + "x");
      await put("legal/documents/" + documentId, {
        name,
        id: documentId,
        kind: "contract",
        status: "enabled",
      });
      const scene = { name, key: name, kind: "reader", items: [{ documentKey: name }] };
      const sceneId = await create(clean, "legal/scenes", scene);
      await put("legal/scenes/" + sceneId, { ...scene, id: sceneId });
    }));
  await test("OAuth 测试应用创建、修改和移除", () =>
    lifecycle(test, async (clean) => {
      const name = tag(),
        data = { name, client_type: "public", redirect_uris: ["http://127.0.0.1:8848/qa"] };
      const { client } = await post("oauth-clients", data);
      assert.ok(client.id);
      clean.push([
        name,
        async () => {
          await del("oauth-clients/" + client.id);
          assert.ok(!(await find("oauth-clients", name, "name", "keyword")));
        },
      ]);
      assert.equal((await post("oauth-clients/" + client.id + "/revoke-all")).revoked, 0);
      await put("oauth-clients/" + client.id, { ...data, name: name + "x" });
      assert.equal((await find("oauth-clients", name + "x", "name", "keyword"))?.id, client.id);
    }));
  await test("消息类型与模板增改、重复和删除", () =>
    lifecycle(test, async (clean) => {
      const name = tag(),
        notice = 1;
      const type = { name, code: name, kind: notice, status: disabled, defaultChannels: ["inapp"] };
      const typeId = await create(clean, "notify/types", type);
      await bad("notify/types", type);
      await put("notify/types/" + typeId, { ...type, description: "QA" });
      assert.equal((await find("notify/types", name)).description, "QA");
      const template = { typeCode: name, title: name, body: "<p>测试正文</p>" };
      const id = await create(clean, "notify/templates", template, "typeCode");
      await bad("notify/templates", template);
      await put("notify/templates/" + id, { ...template, title: name + "x" });
      assert.equal((await find("notify/templates", name, "typeCode")).title, name + "x");
    }));
  await test("短信草稿新增、编辑、查询与删除", () =>
    lifecycle(test, async (clean) => {
      const name = tag();
      const data = { name, code: name, category: "notification", content: "测试草稿", status: "draft" };
      const list = async () =>
        rows(await post("sms/templates/list", { code: name, page: 1, pageSize: 10 }));
      assert.equal((await list()).length, 0);
      await post("sms/templates", data);
      clean.push([
        "短信草稿 " + name,
        async () => {
          const item = (await list()).find((x) => x.code === name);
          assert.ok(item?.id);
          await del("sms/templates/" + item.id);
          assert.equal((await list()).length, 0);
        },
      ]);
      const item = (await list()).find((x) => x.code === name);
      assert.equal(item.status, "draft");
      const path = "sms/templates/" + item.id;
      await put(path, { ...data, content: "已编辑草稿" });
      assert.equal((await q(path)).content, "已编辑草稿");
    }));
  for (const p of [
    "sms/providers",
    "sms/channels",
    "sms/templates",
    "tenants",
    "tenant-managers",
    "users/members",
    "notify/types",
    "notify/templates",
    "legal/acceptances",
  ])
    await test("拒绝缺失业务字段 " + p, () => bad(p));
  for (const p of ["events/outbox", "events/inbox", "scheduler/jobs", "scheduler/runs"]) {
    const item = rows(await q(p))[0];
    if (item?.id) await test("列表进入详情 " + p, async () => assert.ok(await q(p + "/" + item.id)));
  }
  await test("通知模板预览", async () => {
    const d = await post("notify/templates/preview", { title: "QA", body: "测试正文", vars: {} });
    assert.equal(d.title, "QA");
    assert.ok(d.body.includes("测试正文"));
  });
  await test("停用版 APP 新增、修改及重复校验", () =>
    lifecycle(test, async (clean) => {
      const version = String(Date.now());
      const payload = {
        version,
        versionName: "1.2.3",
        apkUrl: "https://example.invalid/qa.apk",
        apkType: android,
        status: inactive,
      };
      const id = await create(clean, "app-versions", payload, "version");
      await bad("app-versions", payload);
      await put("app-versions/" + id + "/status", { id, status: inactive });
      await put("app-versions/" + id, { ...payload, id, versionName: "1.2.4" });
      const item = await find("app-versions", version, "version");
      assert.equal(item.versionName, "1.2.4");
      assert.equal(item.status, inactive);
    }));
  await test("Excel 模板下载、部分导入、错误导出、批量删除", () =>
    lifecycle(test, async (clean) => {
      const template = await excel("users/import-template");
      const name = tag(),
        invalid = tag(),
        secret = randomBytes(12).toString("hex");
      const file = { stdout: workbook(template, name, invalid, secret) };
      const form = {
        file: {
          name: "qa.xlsx",
          mimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
          buffer: file.stdout,
        },
      };
      for (const key of [name, invalid]) {
        assert.ok(!(await find("users", key, "username")));
        clean.push([
          "导入 " + key,
          async () => {
            const row = await find("users", key, "username");
            if (row) await del("users/" + row.id);
            assert.ok(!(await find("users", key, "username")));
          },
        ]);
      }
      const data = await post("users/import", form);
      assert.equal(data.created, 1);
      assert.equal(data.failed, 1);
      assert.equal(data.errors[0].row, 3);
      assert.ok(!JSON.stringify(data).includes(secret));
      await excel("users/import-errors/export", { errors: data.errors });
      const item = await find("users", name, "username");
      assert.ok(item?.id);
      await post("users/batch-delete", { ids: [item.id] });
      assert.ok(!(await find("users", name, "username")));
    }));
  await extended(test, { create, lifecycle, find });
  tenant.pages = [];
  function collect(nodes) {
    for (const item of nodes) {
      if (item.children?.length) collect(item.children);
      else if (item.path?.endsWith("/index")) tenant.pages.push([item.path, item.meta.title]);
    }
  }
  collect(await q("users/me/menus"));
  assert.ok(tenant.pages.length >= 30);
  return tenant;
}
export function workbook(template, name, invalid, secret) {
  const input = Buffer.concat([
    Buffer.from(JSON.stringify({ name, bad: invalid, password: secret }) + "\n"),
    template,
  ]);
  const file = spawnSync("python", ["sheet.py"], { input, timeout: 20000 });
  assert.ok(file.status === 0, "请检查 Python、openpyxl 和导入模板表头");
  assert.equal(file.stdout.subarray(0, 2).toString(), "PK");
  return file.stdout;
}
