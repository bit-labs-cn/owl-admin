import { userGroupAPI, type AdminUserRow } from "../api/admin/userGroup";
import { pickPageList } from "./page";

const PHONE_RE = /^1\d{10}$/;

export interface GroupPhonePreview {
  totalUsers: number;
  validPhones: string[];
  noPhoneUsers: Array<{ id: string; label: string }>;
}

function userLabel(u: AdminUserRow): string {
  const nickname = (u.nickname ?? "").trim();
  const username = (u.username ?? "").trim();
  return nickname || username || String(u.id ?? "");
}

function normalizePhone(raw: unknown): string {
  return String(raw ?? "").trim();
}

/** 分页拉取用户组内全部用户 */
export async function fetchAllUsersByGroupId(groupId: string): Promise<AdminUserRow[]> {
  const out: AdminUserRow[] = [];
  const seen = new Set<string>();
  const pageSize = 100;
  const maxPages = 50;

  for (let page = 1; page <= maxPages; page++) {
    const res = await userGroupAPI.getUsersByGroupId(groupId, { page, pageSize });
    const { list, total } = pickPageList<AdminUserRow>(res);
    for (const u of list) {
      const id = String(u.id ?? "");
      if (!id || seen.has(id)) continue;
      seen.add(id);
      out.push(u);
    }
    if (list.length < pageSize || (total > 0 && out.length >= total)) break;
  }
  return out;
}

/** 从用户列表提取有效手机号（去重） */
export function buildGroupPhonePreview(users: AdminUserRow[]): GroupPhonePreview {
  const phoneSet = new Set<string>();
  const noPhoneUsers: GroupPhonePreview["noPhoneUsers"] = [];

  for (const u of users) {
    const phone = normalizePhone(u.phone);
    if (PHONE_RE.test(phone)) {
      phoneSet.add(phone);
      continue;
    }
    noPhoneUsers.push({ id: String(u.id ?? ""), label: userLabel(u) });
  }

  return {
    totalUsers: users.length,
    validPhones: [...phoneSet],
    noPhoneUsers
  };
}

export function chunkArray<T>(items: T[], size: number): T[][] {
  const chunks: T[][] = [];
  for (let i = 0; i < items.length; i += size) {
    chunks.push(items.slice(i, i + size));
  }
  return chunks;
}
