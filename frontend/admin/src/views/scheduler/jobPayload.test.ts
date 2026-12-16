import test from "node:test";
import assert from "node:assert/strict";
import { applyActionParamDefaults, buildSchedulerJobPayload, validateActionParams } from "./jobPayload.ts";

test("applyActionParamDefaults and validateActionParams handle defaults and bounds", () => {
  const action = {
    code: "notify.send",
    name: "发送通知",
    description: "",
    params: [
      { name: "limit", label: "条数", type: "int", required: true, default: "10", min: 1, max: 100 },
      { name: "mode", label: "模式", type: "select", required: true, options: [{ label: "快", value: "fast" }] }
    ]
  };
  const params: Record<string, string> = {};
  applyActionParamDefaults(action, params);
  assert.equal(params.limit, "10");
  assert.equal(params.mode, "");

  assert.equal(validateActionParams(action, params), "请填写模式");
  params.mode = "invalid";
  assert.equal(validateActionParams(action, params), "模式的取值不在候选范围内");
  params.mode = "fast";
  params.limit = "200";
  assert.equal(validateActionParams(action, params), "条数不能大于 100");
  params.limit = "20";
  assert.equal(validateActionParams(action, params), "");
});

test("buildSchedulerJobPayload validates HTTP and Shell jobs", () => {
  const badHttp = buildSchedulerJobPayload(
    {
      name: "hook",
      description: "",
      cron: "* * * * *",
      timezone: "UTC",
      timeoutSeconds: 30,
      maxAttempts: 1,
      retryBackoffSeconds: 60,
      overlapPolicy: 1,
      scriptType: 2,
      actionCode: "",
      actionParams: {},
      httpMethod: "POST",
      httpURL: "ftp://example.com",
      httpHeaders: "",
      httpBody: "",
      httpContentType: "application/json",
      httpSuccessStatus: "200"
    },
    undefined
  );
  assert.equal(badHttp.ok, false);

  const okShell = buildSchedulerJobPayload(
    {
      name: "clean",
      description: "nightly",
      cron: "0 2 * * *",
      timezone: "UTC",
      timeoutSeconds: 60,
      maxAttempts: 1,
      retryBackoffSeconds: 60,
      overlapPolicy: 1,
      scriptType: 3,
      actionCode: "",
      actionParams: {},
      shellCommand: "echo ok",
      shellWorkingDir: "/tmp"
    } as any,
    undefined
  );
  assert.equal(okShell.ok, true);
});
