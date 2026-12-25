import { spawnSync } from "node:child_process";
import fs from "node:fs";
import assert from "node:assert/strict";

export function isolated(dir) {
  const args = [
    "test",
    "-json",
    "-count=1",
    "./app/notification/...",
    "./app-sms/handle/v1",
    "./app-sms/service",
    "./app/handle/v1",
    "./app/service",
    "./app/provider/oauth2",
    "./app/tenant",
    "./app/middleware",
  ];
  const go = spawnSync("go", args, {
    cwd: "../..",
    encoding: "utf8",
    timeout: 240000,
    maxBuffer: 32 * 1024 * 1024,
  });
  const routes = new Set(),
    passed = [],
    failed = [],
    packages = [];
  for (const line of (go.stdout || "").split("\n")) {
    if (!line.startsWith("{")) continue;
    const e = JSON.parse(line);
    const name = e.Package + (e.Test ? " " + e.Test : "");
    if (e.Action === "pass") (e.Test ? passed : packages).push(name);
    if (e.Action === "fail") failed.push(name);
    const m = e.Output?.match(
      /\b(GET|PUT|POST|DELETE) (\/(?:sms|notify|oauth)\/[^ ]+) success=(true|false)/,
    );
    if (m) routes.add(m[1] + " " + m[2]);
  }
  fs.writeFileSync(
    dir + "/isolated.json",
    JSON.stringify({ packages, passed, failed, handlers: [...routes].sort() }, null, 2) + "\n",
  );
  assert.ok(
    !go.error && go.status === 0 && passed.length > 0 && !failed.length,
    "Go 测试失败 " + (go.error?.message || failed.join(", ") || go.stderr?.slice(0, 180)),
  );
  assert.ok(
    passed.some((x) => x.endsWith(" TestInboxExplicitSelection")) &&
      passed.some((x) => x.endsWith(" TestPendingAccountHandlers")) &&
      passed.some((x) => x.endsWith(" TestDeliveredNotificationCannotRetry")) &&
      passed.some((x) => x.endsWith(" TestSMSLocalLifecycle")),
    "缺少隔离回归测试",
  );
  return routes;
}
