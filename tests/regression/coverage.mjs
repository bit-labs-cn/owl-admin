import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
export function inventory(dir, calls, handlers) {
  const repo = [process.env.OWL_REPO, "../..", "D:/project/bit-labs/owl-admin"].find(
    (p) => p && fs.existsSync(path.join(p, "app/route/api.go")),
  );
  if (!repo) return;
  const routes = new Set();
  for (const file of ["app/route/api.go", "app-sms/route/api.go", "app/notification/route/api.go"]) {
    const source = fs.readFileSync(path.join(repo, file), "utf8");
    for (const m of source.matchAll(
      /^\s*(?:\w+\.)?(?:Use\(.*?\)\.)?(Get|Post|Put|Delete)\("(\/[^"]+)"/gm,
    ))
      routes.add(m[1].toUpperCase() + " " + m[2]);
  }
  const hits = new Map();
  const sorted = [...routes].sort((a, b) => a.split(":").length - b.split(":").length);
  const lines = [
    "# API 覆盖明细",
    "",
    "统计三个业务路由文件中直接声明的 Get、Post、Put、Delete。按请求方法和路径匹配。命中包括异常请求，不能推断业务分支全部通过。",
    "",
    "|路由|HTTP 请求次数|内存处理器|状态|",
    "|---|---|---|---|",
  ];
  for (const [method, url] of calls) {
    const key = method + " /" + url;
    const route = sorted.find(
      (r) =>
        r === key || (r.includes(":") && new RegExp("^" + r.replace(/:\w+/g, "[^/]+") + "$").test(key)),
    );
    if (route) hits.set(route, (hits.get(route) || 0) + 1);
  }
  const extra = [...handlers].filter((r) => routes.has(r) && !hits.has(r));
  for (const r of routes)
    lines.push(
      "|" +
        r +
        "|" +
        (hits.get(r) || "—") +
        "|" +
        (handlers.has(r) ? "是" : "—") +
        "|" +
        (hits.has(r) ? "已请求" : handlers.has(r) ? "仅隔离" : "未测") +
        "|",
    );
  lines.splice(
    2,
    0,
    "本机 HTTP 命中 " +
      hits.size +
      " / " +
      routes.size +
      "，另有 " +
      extra.length +
      " 条仅在内存中调用真实处理器。两种方式均未命中 " +
      (routes.size - hits.size - extra.length) +
      " 条。",
    "",
  );

  fs.writeFileSync(dir + "/coverage.md", lines.join("\n") + "\n");
  let revision = "未知";
  try {
    revision = execFileSync("git", ["rev-parse", "--short", "HEAD"], {
      cwd: repo,
      encoding: "utf8",
    }).trim();
  } catch {}
  fs.writeFileSync(
    dir + "/environment.json",
    JSON.stringify(
      {
        revision,
        node: process.version,
        os: process.platform,
        playwright: JSON.parse(fs.readFileSync("node_modules/playwright/package.json")).version,
        localChanges: !!execFileSync("git", ["status", "--porcelain"], {
          cwd: repo,
          encoding: "utf8",
        }).trim(),
      },
      null,
      2,
    ) + "\n",
  );
}
