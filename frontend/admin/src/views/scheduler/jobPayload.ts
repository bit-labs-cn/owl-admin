import type { SchedulerAction, SchedulerJobFormData } from "./types";

const SCRIPT_TYPE_HTTP = 2;
const SCRIPT_TYPE_SHELL = 3;
const SCRIPT_TYPE_ACTION = 4;

export type PayloadResult =
  | { ok: true; data: Record<string, unknown> }
  | { ok: false; message: string };

/** 将动作参数默认值合并到表单参数对象中（仅补空，不覆盖已有值）。 */
export function applyActionParamDefaults(
  action: SchedulerAction | undefined,
  actionParams: Record<string, string>
) {
  if (!action) return;
  for (const param of action.params) {
    if (actionParams[param.name] == null) {
      actionParams[param.name] = param.default ?? "";
    }
  }
}

/** 校验「调用方法」类型的动态参数。 */
export function validateActionParams(
  action: SchedulerAction | undefined,
  actionParams: Record<string, string>
): string {
  if (!action) return "请选择要调用的方法";
  for (const param of action.params) {
    const raw = String(actionParams[param.name] ?? "").trim();
    if (param.required && !raw) {
      return `请填写${param.label}`;
    }
    if (param.type === "int" && raw) {
      const value = Number(raw);
      if (!Number.isInteger(value)) return `${param.label}必须是整数`;
      if (param.min != null && value < param.min) return `${param.label}不能小于 ${param.min}`;
      if (param.max != null && value > param.max) return `${param.label}不能大于 ${param.max}`;
    }
    if (
      param.type === "select" &&
      raw &&
      !param.dynamic &&
      !(param.options ?? []).some(option => option.value === raw)
    ) {
      return `${param.label}的取值不在候选范围内`;
    }
  }
  return "";
}

/** 校验定时任务表单并构造后端提交数据。 */
export function buildSchedulerJobPayload(
  form: SchedulerJobFormData,
  selectedAction: SchedulerAction | undefined
): PayloadResult {
  const base = {
    name: form.name.trim(),
    description: form.description.trim(),
    cron: form.cron.trim(),
    timezone: form.timezone.trim(),
    timeoutSeconds: form.timeoutSeconds,
    maxAttempts: form.maxAttempts,
    retryBackoffSeconds: form.retryBackoffSeconds,
    overlapPolicy: form.overlapPolicy,
    scriptType: form.scriptType
  };

  if (form.scriptType === SCRIPT_TYPE_ACTION) {
    const error = validateActionParams(selectedAction, form.actionParams);
    if (error) return { ok: false, message: error };
    return {
      ok: true,
      data: {
        ...base,
        actionCode: form.actionCode,
        actionParams: { ...form.actionParams }
      }
    };
  }

  if (form.scriptType === SCRIPT_TYPE_SHELL) {
    if (!form.shellCommand.trim()) {
      return { ok: false, message: "请填写要执行的命令" };
    }
    return {
      ok: true,
      data: {
        ...base,
        scriptConfig: JSON.stringify({
          command: form.shellCommand.trim(),
          workingDir: form.shellWorkingDir.trim()
        })
      }
    };
  }

  const url = form.httpURL.trim();
  if (!url) {
    return { ok: false, message: "请填写请求地址" };
  }
  if (!/^https?:\/\//i.test(url)) {
    return { ok: false, message: "请求地址只支持 http 或 https" };
  }

  let headers: Record<string, string> = {};
  if (form.httpHeaders.trim()) {
    try {
      const parsed = JSON.parse(form.httpHeaders);
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
        headers = parsed as Record<string, string>;
      } else {
        return { ok: false, message: "请求头必须是 JSON 对象" };
      }
    } catch {
      return { ok: false, message: "请求头不是合法的 JSON" };
    }
  }

  const successStatus = form.httpSuccessStatus
    .split(",")
    .map(item => item.trim())
    .filter(Boolean)
    .map(item => Number(item));
  if (successStatus.some(item => !Number.isInteger(item) || item < 100 || item > 599)) {
    return { ok: false, message: "成功状态码必须是 100-599 的整数，用逗号分隔" };
  }

  return {
    ok: true,
    data: {
      ...base,
      scriptConfig: JSON.stringify({
        method: form.httpMethod,
        url,
        headers,
        body: form.httpBody,
        contentType: form.httpContentType.trim(),
        successStatus
      })
    }
  };
}
