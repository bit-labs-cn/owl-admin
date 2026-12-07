import type { SmsProviderTypeField } from "../../api/sms/provider";

/** 根据 schema 生成空配置 */
export function emptyConfigFromFields(fields: SmsProviderTypeField[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const f of fields) {
    out[f.key] = f.default ?? "";
  }
  return out;
}

/** 将表单配置项序列化为后端 configJson */
export function buildConfigJson(fields: SmsProviderTypeField[], values: Record<string, string>): string {
  const out: Record<string, string> = {};
  for (const f of fields) {
    let v = (values[f.key] ?? "").trim();
    if (!v) v = (f.default ?? "").trim();
    if (v) out[f.key] = v;
  }
  return JSON.stringify(out);
}

/** 合并已有配置与 schema 默认值 */
export function mergeConfigValues(
  fields: SmsProviderTypeField[],
  existing?: Record<string, string>
): Record<string, string> {
  const base = emptyConfigFromFields(fields);
  if (!existing) return base;
  for (const f of fields) {
    if (existing[f.key] != null) base[f.key] = existing[f.key];
  }
  return base;
}
