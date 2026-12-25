import { isolated } from "./isolated.mjs";
import { inventory } from "./coverage.mjs";
import fs from "node:fs";
import { closeSession, calls } from "./client.mjs";
import { api } from "./api.mjs";
import { fileURLToPath } from "node:url";
process.chdir(fileURLToPath(new URL(".", import.meta.url)));
const dir = "runs/" + new Date().toISOString().replaceAll(":", "-");
fs.mkdirSync(dir, { recursive: true });
const results = [];
let stage = "API",
  browser = "未启动";
function report() {
  const lines = ["# Owl Admin 回归测试", dir, "浏览器阶段 " + browser];
  for (const phase of ["API", "E2E"]) {
    const list = results.filter((r) => r.stage === phase);
    lines.push(
      "## " + phase + " 通过 " + list.filter((r) => r.ok).length + " / " + list.length,
      "|结果|用例|耗时 ms|说明|",
      "|---|---|---|---|",
    );
    for (const r of list)
      lines.push(
        "|" + [r.ok ? "通过" : "失败", r.name, r.ms, r.error.replace(/[|\r\n]/g, " ")].join("|") + "|",
      );
  }
  fs.writeFileSync(dir + "/report.md", lines.join("\n") + "\n");
  fs.writeFileSync(dir + "/results.json", JSON.stringify({ browser, results }, null, 2) + "\n");
}
async function test(name, fn) {
  const start = Date.now();
  let error = "",
    ok = false;
  try {
    await fn();
    ok = true;
  } catch (e) {
    error = String(e.message)
      .replace(/\x1b\[[0-9;]*m/g, "")
      .slice(0, 450);
    console.error(
      name,
      error,
      e.stack?.split("\n").find((l) => l.includes(".mjs:")),
    );
  }
  results.push({ stage, name, ok, error, ms: Date.now() - start });
  report();
  return ok;
}
const suites = { all: "./browser.mjs", github: "./github-browser.mjs", mfa: "./mfa-ui.mjs" };
let tenant,
  handlers = new Set();
try {
  if (
    await test("Go 隔离处理器与业务回归", () => {
      handlers = isolated(dir);
    })
  )
    tenant = await api(test);
  if (tenant && process.argv[2] === "github")
    await (await import("./github-api.mjs")).githubApi(test, calls);
} catch (e) {
  await test("API 异常中止", () => {
    throw e;
  });
}
fs.writeFileSync(dir + "/api-calls.json", JSON.stringify(calls) + "\n");
try {
  inventory(dir, calls, handlers);
} catch (e) {
  await test("生成路由覆盖表", () => {
    throw e;
  });
}
if (!tenant || results.some((r) => !r.ok)) {
  browser = "API 未通过，禁止启动";
  process.exitCode = 1;
} else if (Object.hasOwn(suites, process.argv[2])) {
  stage = "E2E";
  browser = "运行中";
  await test("浏览器执行与录像收尾", async () =>
    await (await import(suites[process.argv[2]])).run(test, dir, tenant));
  if (results.some((r) => !r.ok)) process.exitCode = 1;
  browser = process.exitCode ? "失败" : "通过";
}
if (!(await test("结束本轮接口会话", closeSession))) {
  process.exitCode = 1;
  if (stage === "E2E") browser = "收尾失败";
}
report();
console.log(dir, browser, results.filter((r) => r.ok).length + "/" + results.length);
