import { chromium } from "playwright";
import assert from "node:assert/strict";
import { randomBytes } from "node:crypto";
import fs from "node:fs";
import { deviceId, user, password, request } from "./client.mjs";
import { find, workbook } from "./api.mjs";

export async function run(test, dir, tenant) {
  const browser = await chromium.launch({
    channel: "msedge",
    headless: process.env.OWL_HEADLESS === "1",
  });
  const size = { width: 1440, height: 900 };
  try {
    const context = await browser.newContext({
      viewport: size,
      recordVideo: { dir, size },
      locale: "zh-CN",
    });
    fs.writeFileSync(dir + "/browser-version.txt", "Microsoft Edge " + browser.version() + "\n");
    const page = await context.newPage();
    const video = page.video();
    page.setDefaultTimeout(6500);
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message.slice(0, 120)));
    page.on("response", async (response) => {
      const path = new URL(response.url()).pathname;
      if (response.status() >= 400) errors.push(response.status() + " " + path);
      else if (path.startsWith("/api/") && response.headers()["content-type"]?.includes("json")) {
        const result = await response.json().catch(() => null);
        if (result?.success === false) errors.push(path + " " + result.code + " " + result.msg);
      }
    });
    const root = "http://localhost:8848/#";
    const button = (scope, name) =>
      scope
        .getByRole("button", { name, exact: typeof name === "string" })
        .filter({ visible: true })
        .first();
    const shot = async (label) => page.screenshot({ path: dir + "/" + label + ".png" }).catch(() => {});
    const check = async (name, fn) =>
      test(name, async () => {
        errors.length = 0;
        try {
          await fn();
          await page.waitForTimeout(350);
          assert.ok(!errors.length, errors.slice(0, 4).join(" / "));
        } catch (e) {
          await shot("failure-" + fs.readdirSync(dir).length);
          throw e;
        }
      });
    const switcher = page.locator("button.tenant-switch:visible").first();
    const markers = {
      "sms/dashboard": "今日状态分布",
      "sms/provider": "服务商管理",
      "sms/channel": "通道管理",
      "sms/template": "模板管理",
      "sms/send": "发送方式",
      "sms/message": "发送日志",
      "notify/inbox": "我的消息",
      "notify/send": "立即发送",
      "notify/schedule": "定时发送",
      "notify/message": "消息记录",
      "notify/type": "新增类型",
      "notify/template": "消息模板",
      "notify/delivery": "发送记录",
      "notify/announcement": "公告列表",
      "oauth-client": "注册 OAuth 应用",
      "oauth-grant": "授权用户",
      "sso-session": "SSO 会话",
      user: "新增用户",
      role: "新增角色",
      "user-group": "新增用户组",
      dept: "新增部门",
      position: "新增岗位",
      tenant: "租户编码",
      "tenant/manager": "可管理组织",
      menu: "菜单名称",
      api: "请求方式",
      dict: "字典列表",
      "app-version": "APP升级",
      legal: "性质",
      setting: "站点",
      scheduler: "所属子系统",
      "login-log": "登录日志",
      "operation-log": "操作日志",
      "event/workbench": "发件箱",
      "event/log": "事件类型",
      "tools/password": "计算密文",
      "tools/server": "CPU",
      "tools/codec": "格式化",
    };
    async function visit(path) {
      const marker = markers[path.replace(/^\/(system\/)?/, "").replace(/\/index$/, "")];
      assert.ok(marker, "新菜单缺少页面断言 " + path);
      await page.evaluate((p) => {
        location.hash = p;
      }, path);
      const content = page.locator(".app-main:visible,.app-main-nofixed-header:visible").first();
      await content
        .getByText(marker, { exact: false })
        .filter({ visible: true })
        .first()
        .waitFor({ timeout: 16000 });
      if (path === "/system/notify/send/index") {
        await page.locator(".content-form .el-select__wrapper:visible").first().click();
        await page.locator(".el-select-dropdown__item:visible").first().waitFor();
        await shot("notification-options");
        await page.keyboard.press("Escape");
      }
      await page.waitForTimeout(450);
      assert.equal(new URL(page.url()).hash, "#" + path);
      assert.ok((await content.innerText()).includes(marker));
    }
    try {
      await context.addInitScript((id) => {
        if (location.origin === "http://localhost:8848") localStorage.setItem("owl-device-id", id);
      }, deviceId + "-web");
      if (
        !(await check("登录表单必填校验与正常登录", async () => {
          await page.goto(root + "/login", { timeout: 45000, waitUntil: "domcontentloaded" });
          const submit = page.locator(".login-submit-btn:visible");
          await submit.click({ timeout: 30000 });
          await page.locator(".el-form-item__error:visible").first().waitFor();
          await page.locator("form:visible input:visible").first().fill(user);
          await page.locator("input[type=password]:visible").fill(password);
          await submit.click();
          await switcher.waitFor({ timeout: 150000 });
        }))
      )
        return;
      if (
        !(await check("平台切入租户", async () => {
          await switcher.click();
          await page.getByRole("menuitem").filter({ hasText: tenant.name }).last().click();
          await page
            .locator("button.tenant-switch:visible")
            .filter({ hasText: tenant.name })
            .first()
            .waitFor();
        }))
      )
        return;
      for (const [path, title] of tenant.pages) {
        if (!(await check(title + " " + path, () => visit(path)))) {
          await page.reload({ waitUntil: "domcontentloaded", timeout: 30000 });
          await switcher.waitFor({ timeout: 20000 });
        }
      }
      await page.addStyleTag({
        content: 'input[placeholder="请输入用户密码"]{-webkit-text-security:disc!important}',
      });
      await check("租户成员查看与关闭", async () => {
        await visit("/system/tenant/index");
        const row = page.locator("tr:visible").filter({ hasText: tenant.name }).first();
        await button(row, "成员").click();
        const dialog = page.locator(".el-dialog:visible").last();
        await dialog.getByText("成员状态", { exact: true }).first().waitFor();
        await page.keyboard.press("Escape");
        await page.waitForTimeout(300);
        assert.ok(await dialog.isVisible());
        await dialog.locator(".el-dialog__headerbtn").last().click();
        await dialog.waitFor({ state: "hidden" });
      });
      await check("定时任务自定义表达式、时间预览与取消", async () => {
        await visit("/system/scheduler/index");
        await button(page, "新建任务").click();
        await button(page, "设置时间").click();
        const picker = page.locator(".cron-builder-dialog:visible");
        await picker.getByText("自定义表达式", { exact: true }).click();
        const field = picker.getByPlaceholder(/支持 5 段或 6 段/);
        const cron = "0 15 10 * * *";
        const preview = page.waitForResponse(
          (r) =>
            r.url().endsWith("/scheduler/cron/preview") && r.request().postDataJSON()?.cron === cron,
        );
        await field.fill(cron);
        const expected = (await (await preview).json()).data.times;
        await picker.locator(".preview-list span").first().waitFor();
        await page.waitForTimeout(300);
        const times = await picker.locator(".preview-list span").allTextContents();
        assert.ok(times.length > 0 && times.every((t) => t.includes("10:15")));
        assert.equal(times.length, expected.length);
        await shot("cron-preview");
        await button(picker, "确定").click();
        await picker.waitFor({ state: "hidden" });
        await button(page.locator(".el-dialog:visible"), "取消").click();
        await page.locator(".el-dialog:visible").first().waitFor({ state: "hidden" });
      });
      await check("JSON 异常提示、格式化和压缩", async () => {
        await visit("/system/tools/codec/index");
        const input = page.getByPlaceholder("粘贴 JSON");
        await input.fill("{");
        await button(page, "格式化").click();
        await page.locator(".codec-error:visible").waitFor();
        const json = '{"text":"回归测试"}';
        await input.fill(json);
        await button(page, "格式化").click();
        const output = page.locator(".codec-main textarea[readonly]:visible");
        assert.equal(await output.inputValue(), JSON.stringify(JSON.parse(json), null, 2));
        await button(page, "压缩").click();
        assert.equal(await output.inputValue(), json);
      });
      for (const [label, prompt] of [
        ["Base64", "原文或 Base64"],
        ["URL", "原文或已编码文本"],
      ]) {
        await check(label + " 中文及特殊字符往返", async () => {
          await button(page, label).click();
          const input = page.getByPlaceholder(prompt);
          const original = "回归 + /?&=";
          await input.fill(original);
          await button(page, "编码").click();
          const output = page.locator(".codec-main textarea[readonly]:visible");
          const encoded = await output.inputValue();
          assert.equal(
            encoded,
            label === "URL" ? encodeURIComponent(original) : Buffer.from(original).toString("base64"),
          );
          await input.fill(encoded);
          await button(page, "解码").click();
          assert.equal(await output.inputValue(), original);
        });
      }
      await check("生成随机密码", async () => {
        await visit("/system/tools/password/index");
        await button(page, "生成").click();
        await page.locator(".password-list code:visible").first().waitFor();
      });
      for (const [slug, label, path, extra] of [
        ["position", "岗位", "position"],
        ["dept", "部门", "dept"],
        ["role", "角色", "roles", "角色标识"],
        ["user-group", "用户组", "user-groups", "用户组编码"],
        ["user", "用户", "users"],
      ]) {
        await check(label + " 必填校验、新增、搜索、修改、删除", async () => {
          const isUser = slug === "user";
          const name = "ui" + randomBytes(5).toString("hex");
          const updated = name + "x";
          const dialog = page.locator(".el-dialog:visible").last();
          const field = isUser ? "username" : "name";
          const lookup = async () =>
            (await find(path, name, field)) || (!isUser && (await find(path, updated)));
          const fill = (prompt, value) =>
            dialog.getByPlaceholder("请输入" + prompt, { exact: true }).fill(value);
          const search = async (text) => {
            await page
              .getByPlaceholder("请输入" + label + "名称", { exact: true })
              .first()
              .fill(text);
            await button(page, "搜索").click();
          };
          const row = (text) => page.locator("tr:visible").filter({ hasText: text }).first();
          const save = async () => {
            await button(dialog, "确定").click();
            await dialog.waitFor({ state: "hidden" });
          };
          await visit("/system/" + slug + "/index");
          assert.ok(!(await lookup()));
          try {
            await button(page, "新增" + label).click();
            await button(dialog, "确定").click();
            await dialog.locator(".el-form-item__error:visible").first().waitFor();
            if (isUser) {
              await fill("账号", name);
              await fill("用户昵称", name);
              await page.addStyleTag({
                content: 'input[placeholder="请输入用户密码"]{-webkit-text-security:disc!important}',
              });
              await fill("用户密码", randomBytes(12).toString("hex"));
            } else {
              await fill(label + "名称", name);
              if (extra) await fill(extra, name);
            }
            await save();
            await search(name);
            await row(name).waitFor();
            await button(row(name), "修改").click();
            await fill(isUser ? "用户昵称" : label + "名称", updated);
            await save();
            await search(isUser ? name : updated);
            await row(updated).waitFor();
            const item = await lookup();
            assert.ok(item?.id);
            await shot("edited-" + slug);
            await button(row(updated), "删除").click();
            await button(page.locator(".el-popconfirm:visible"), /确定|确认|是/).click();
            await row(updated).waitFor({ state: "hidden" });
            assert.ok(!(await lookup()));
          } catch (e) {
            await shot(slug);
            const item = await lookup();
            if (item?.id) await request(path + "/" + item.id, "DELETE");
            await page.reload({ waitUntil: "domcontentloaded" });
            throw e;
          }
        });
      }
      for (const [slug, label, path, prompt, keyPrompt] of [
        ["system/legal", "条款", "legal/documents", "给人看的名称", "例如 terms，小写字母开头"],
        ["system/notify/type", "类型", "notify/types", "请输入类型名称", "例如 approval.todo"],
        ["sms/template", "模板", "sms/templates", "如：登录验证码", "如：LOGIN_VERIFY"],
      ]) {
        await check(label + " 新增、搜索、编辑及删除", async () => {
          const isSms = slug === "sms/template",
            isType = label === "类型";
          const name = "ui" + randomBytes(6).toString("hex");
          const updated = name + "x";
          const lookup = async () =>
            isSms
              ? (
                  await request("sms/templates/list", "POST", { code: name, page: 1, pageSize: 10 })
                ).list?.find((x) => x.code === name)
              : (await find(path, name)) || (await find(path, updated));
          const dialog = page.locator(".el-dialog:visible").last();
          const save = async () => {
            await button(dialog, "确定").click();
            await dialog.waitFor({ state: "hidden" });
          };
          const row = (text) => page.locator("tr:visible").filter({ hasText: text }).first();
          await visit("/" + slug + "/index");
          assert.ok(!(await lookup()));
          try {
            await button(page, isSms ? "添加模板" : "新增" + label).click();
            await dialog.getByPlaceholder(keyPrompt).fill(name);
            await dialog.getByPlaceholder(prompt).fill(name);
            if (isSms) await dialog.getByPlaceholder(/如：您的验证码/).fill("回归测试草稿");
            await save();
            const search = isType
              ? page.locator("form.search-form:visible input:visible").first()
              : page.getByPlaceholder(label + "名称", { exact: true });
            await search.fill(name);
            await button(page, "搜索").click();
            await button(row(name), label === "条款" ? "修改" : "编辑").click();
            await dialog.getByPlaceholder(prompt).fill(updated);
            await save();
            await row(updated).waitFor();
            assert.equal((await lookup())?.name, updated);
            await button(row(updated), "删除").click();
            await button(
              page.locator(isType ? ".el-message-box:visible" : ".el-popconfirm:visible"),
              /确定|确认|是/,
            ).click();
            await row(updated).waitFor({ state: "hidden" });
            assert.ok(!(await lookup()));
          } catch (e) {
            await shot("failed-" + label);
            const item = await lookup();
            if (item?.id) await request(path + "/" + item.id, "DELETE");
            await page.reload({ waitUntil: "domcontentloaded", timeout: 30000 });
            throw e;
          }
        });
      }
      await check("Excel 下载、非法扩展名、混合导入与导出错误", async () => {
        await visit("/system/user/index");
        const name = "ui" + randomBytes(5).toString("hex"),
          bad = name + "b";
        const get = (key) => find("users", key, "username");
        assert.ok(!(await get(name)) && !(await get(bad)));
        await button(page, "批量导入").click();
        const dialog = page.locator(".el-dialog:visible").last();
        const download = async (label) => {
          const wait = page.waitForEvent("download");
          await button(dialog, label).click();
          const data = await wait;
          const bytes = fs.readFileSync(await data.path());
          assert.equal(bytes.subarray(0, 2).toString(), "PK");
          return bytes;
        };
        try {
          const template = await download("下载导入模板");
          const file = dialog.locator("input[type=file]");
          await file.setInputFiles({
            name: "qa.txt",
            mimeType: "text/plain",
            buffer: Buffer.from("qa"),
          });
          await page.getByText("请上传 Excel 文件（.xlsx）", { exact: true }).waitFor();
          const bytes = workbook(template, name, bad, randomBytes(10).toString("hex"));
          await file.setInputFiles({
            name: "qa.xlsx",
            mimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
            buffer: bytes,
          });
          await dialog.locator(".import-result").waitFor();
          for (const cls of [".ok", ".bad"]) assert.equal(await dialog.locator(cls).innerText(), "1");
          await download("导出错误");
          assert.ok((await get(name)) && !(await get(bad)));
          await shot("import-results");
        } finally {
          for (const key of [name, bad]) {
            const row = await get(key);
            if (row?.id) await request("users/" + row.id, "DELETE");
            assert.ok(!(await get(key)));
          }
          await dialog.locator(".el-dialog__headerbtn").last().click();
        }
      });
      await check("退出所选测试账号", async () => {
        await page
          .locator(".el-dropdown-link:visible")
          .filter({ has: page.locator("img") })
          .first()
          .click();
        await page.locator(".account-menu:visible button.row").last().click();
        await button(page, "退出所选账号").click();
        await page.locator(".login-submit-btn:visible").waitFor();
      });
    } finally {
      await context.close();

      await video.saveAs(dir + "/workflow.webm");
      await video.delete();
      assert.ok(fs.statSync(dir + "/workflow.webm").size > 1000);
    }
  } finally {
    await browser.close();
  }
}
