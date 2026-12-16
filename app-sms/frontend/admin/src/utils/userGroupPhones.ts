import { userGroupAPI, type AdminUserRow } from "../api/admin/userGroup";
import { pickPageList } from "./page";

const PHONE_RE = /^1\d{10}$/;

export interface GroupPhonePreview {
  totalUsers: number;
  expectedTotal: number;
  isComplete: boolean;
  truncatedReason?: string;
  validPhones: string[];
  noPhoneUsers: Array<{ id: string; label: string }>;
}

export interface GroupUsersFetchResult {
  users: AdminUserRow[];
  expectedTotal: number;
  isComplete: boolean;
  truncatedReason?: string;
}

function userLabel(u: AdminUserRow): string {
  const nickname = (u.nickname ?? "").trim();
  const username = (u.username ?? "").trim();
  return nickname || username || String(u.id ?? "");
}

function normalizePhone(raw: unknown): string {
  return String(raw ?? "").trim();
}

/** 分页拉取用户组内全部用户，并检查是否完整取全 */
export async function fetchAllUsersWithMeta(
  groupId: string,
  options?: { shouldContinue?: () => boolean }
): Promise<GroupUsersFetchResult> {
  const out: AdminUserRow[] = [];
  const seen = new Set<string>();
  const pageSize = 100;
  let expectedTotal = 0;
  let fetchedRows = 0;

  for (let page = 1; ; page++) {
    if (options?.shouldContinue && !options.shouldContinue()) {
      return { users: out, expectedTotal, isComplete: false, truncatedReason: "已取消加载" };
    }
    const res = await userGroupAPI.getUsersByGroupId(groupId, { page, pageSize });
    const { list, total } = pickPageList<AdminUserRow>(res);
    if (total > expectedTotal) expectedTotal = total;
    fetchedRows += list.length;

    const before = out.length;
    for (const u of list) {
      const id = String(u.id ?? "");
      if (!id || seen.has(id)) continue;
      seen.add(id);
      out.push(u);
    }

    if (list.length > 0 && out.length === before) {
      return {
        users: out,
        expectedTotal,
        isComplete: false,
        truncatedReason: "分页结果重复，未能加载全部成员"
      };
    }

    if (total > 0 && fetchedRows >= total) {
      return { users: out, expectedTotal: total, isComplete: true };
    }

    if (list.length === 0) {
      if (total > 0 && fetchedRows < total) {
        return {
          users: out,
          expectedTotal: total,
          isComplete: false,
          truncatedReason: `接口返回总数为 ${total}，实际仅拉取 ${out.length} 名成员`
        };
      }
      return { users: out, expectedTotal: out.length, isComplete: true };
    }

    if (list.length < pageSize) {
      if (total > 0 && fetchedRows < total) {
        return {
          users: out,
          expectedTotal: total,
          isComplete: false,
          truncatedReason: `分页可能被服务端截断：已加载 ${out.length}/${total} 名成员`
        };
      }
      return { users: out, expectedTotal: total || out.length, isComplete: true };
    }
  }
}

/** 分页拉取用户组内全部用户 */
export async function fetchAllUsersByGroupId(groupId: string): Promise<AdminUserRow[]> {
  const res = await fetchAllUsersWithMeta(groupId);
  if (!res.isComplete && res.truncatedReason === "分页结果重复，未能加载全部成员") {
    throw new Error("用户组分页未取得新成员");
  }
  return res.users;
}

/** 从用户列表提取有效手机号（去重） */
export function buildGroupPhonePreview(
  users: AdminUserRow[],
  meta?: Partial<Pick<GroupUsersFetchResult, "expectedTotal" | "isComplete" | "truncatedReason">>
): GroupPhonePreview {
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
    expectedTotal: meta?.expectedTotal ?? users.length,
    isComplete: meta?.isComplete ?? true,
    truncatedReason: meta?.truncatedReason,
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
