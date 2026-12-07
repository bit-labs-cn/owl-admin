/** 解析后端 providerTplMap JSON（key 为服务商 code） */
export function parseProviderTplMap(raw: string): Record<string, string> {
  if (!raw?.trim()) return {};
  try {
    const obj = JSON.parse(raw) as Record<string, unknown>;
    const out: Record<string, string> = {};
    for (const [code, val] of Object.entries(obj ?? {})) {
      if (typeof val === "string" && val.trim()) out[code] = val.trim();
    }
    return out;
  } catch {
    return {};
  }
}

/** 组装 providerTplMap JSON 字符串 */
export function buildProviderTplMap(byCode: Record<string, string>): string {
  const out: Record<string, string> = {};
  for (const [code, tplId] of Object.entries(byCode)) {
    if (tplId?.trim()) out[code] = tplId.trim();
  }
  return Object.keys(out).length ? JSON.stringify(out) : "";
}

/** 为已配置服务商补齐映射输入项 */
export function mergeProviderTplByCode(
  providers: Array<{ code: string }>,
  existing?: Record<string, string>
): Record<string, string> {
  const merged: Record<string, string> = { ...(existing ?? {}) };
  for (const p of providers) {
    if (merged[p.code] === undefined) merged[p.code] = "";
  }
  return merged;
}
