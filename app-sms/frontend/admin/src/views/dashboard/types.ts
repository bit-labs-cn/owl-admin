import type { SmsDashboardData, SmsDailyStat } from "../../api/sms/dashboard";

export interface DashboardStatCard {
  key: string;
  title: string;
  value: string;
  hint: string;
  accent: string;
  icon: string;
}

export function createStatCards(): DashboardStatCard[] {
  return [
    {
      key: "total",
      title: "今日发送",
      value: "0",
      hint: "本月累计 0",
      accent: "var(--el-color-primary)",
      icon: "ri:send-plane-line"
    },
    {
      key: "success",
      title: "今日成功",
      value: "0",
      hint: "成功率 0%",
      accent: "var(--el-color-success)",
      icon: "ri:checkbox-circle-line"
    },
    {
      key: "failed",
      title: "今日失败",
      value: "0",
      hint: "本月失败 0",
      accent: "var(--el-color-danger)",
      icon: "ri:close-circle-line"
    },
    {
      key: "delivered",
      title: "今日送达",
      value: "0",
      hint: "回执确认",
      accent: "#0891b2",
      icon: "ri:mail-check-line"
    },
    {
      key: "cost",
      title: "今日费用",
      value: "¥0.00",
      hint: "本月 ¥0.00",
      accent: "var(--el-color-warning)",
      icon: "ri:wallet-3-line"
    },
    {
      key: "month",
      title: "本月总量",
      value: "0",
      hint: "成功 0",
      accent: "#7c3aed",
      icon: "ri:bar-chart-2-line"
    }
  ];
}

export function applyDashboardStats(
  cards: DashboardStatCard[],
  data: SmsDashboardData
) {
  const rate = Number(data.successRateToday ?? 0).toFixed(1);
  const byKey = Object.fromEntries(cards.map(c => [c.key, c]));
  byKey.total.value = String(data.totalToday ?? 0);
  byKey.total.hint = `本月累计 ${data.monthTotal ?? 0}`;
  byKey.success.value = String(data.successToday ?? 0);
  byKey.success.hint = `成功率 ${rate}%`;
  byKey.failed.value = String(data.failedToday ?? 0);
  byKey.failed.hint = `本月失败 ${data.monthFailed ?? 0}`;
  byKey.delivered.value = String(data.deliveredToday ?? 0);
  byKey.delivered.hint = "回执确认";
  byKey.cost.value = `¥${Number(data.costToday ?? 0).toFixed(2)}`;
  byKey.cost.hint = `本月 ¥${Number(data.monthCost ?? 0).toFixed(2)}`;
  byKey.month.value = String(data.monthTotal ?? 0);
  byKey.month.hint = `成功 ${data.monthSuccess ?? 0}`;
}

/** 将稀疏日统计补齐为连续日期，便于趋势图渲染 */
export function fillDailyStats(
  stats: SmsDailyStat[] | undefined,
  days = 14
): SmsDailyStat[] {
  const map = new Map<string, SmsDailyStat>();
  for (const item of stats ?? []) {
    const key = normalizeDateKey(item.date);
    if (key) map.set(key, { ...item, date: key });
  }
  const result: SmsDailyStat[] = [];
  const end = new Date();
  end.setHours(0, 0, 0, 0);
  for (let i = days - 1; i >= 0; i--) {
    const d = new Date(end);
    d.setDate(end.getDate() - i);
    const key = formatDateKey(d);
    result.push(
      map.get(key) ?? {
        date: key,
        total: 0,
        sent: 0,
        failed: 0,
        delivered: 0,
        cost: 0
      }
    );
  }
  return result;
}

function normalizeDateKey(raw: string): string {
  if (!raw) return "";
  // 兼容 "2026-07-29" / "2026-07-29T00:00:00Z" / time.Time JSON
  const m = String(raw).match(/^(\d{4}-\d{2}-\d{2})/);
  return m?.[1] ?? "";
}

function formatDateKey(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}
