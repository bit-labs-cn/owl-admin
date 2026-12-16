import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface SmsDailyStat {
  date: string;
  total: number;
  sent: number;
  failed: number;
  delivered: number;
  cost: number;
}

export interface SmsProviderStat {
  providerCode: string;
  total: number;
  success: number;
  failed: number;
  cost: number;
}

export interface SmsStatusItem {
  status: string;
  label: string;
  count: number;
}

/** 与后端 DashboardData JSON 契约一致 */
export interface SmsDashboardData {
  totalToday: number;
  sentToday: number;
  failedToday: number;
  deliveredToday: number;
  successToday: number;
  costToday: number;
  successRateToday: number;
  monthTotal: number;
  monthSuccess: number;
  monthFailed: number;
  monthCost: number;
  providers: string[];
  dailyStats: SmsDailyStat[];
  providerStats: SmsProviderStat[];
  statusToday: SmsStatusItem[];
  dailyStatsUnavailable?: boolean;
  providerStatsUnavailable?: boolean;
  warnings?: string[];
}

class SmsDashboardAPI {
  overview = () => {
    return http.request<Result>("get", "/api/v1/sms/dashboard", undefined, { silentMessage: true });
  };
}

export const smsDashboardAPI = new SmsDashboardAPI();
