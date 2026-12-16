import dayjs from "dayjs";
import { tableIndexColumn, type TablePaginationInput } from "@bit-labs.cn/owl-ui/utils/tableIndexColumn";

export function statusTagType(status: number) {
  if (status >= 200 && status < 300) return "success";
  if (status >= 300 && status < 400) return "primary";
  if (status >= 400 && status < 500) return "warning";
  if (status >= 500) return "danger";
  return "info";
}

export function userTypeMeta(userType?: string): {
  label: string;
  type: "danger" | "primary" | "success" | "info";
} {
  switch (userType) {
    case "super_admin":
      return { label: "平台管理员", type: "danger" };
    case "delegated_admin":
      return { label: "授权组织超管", type: "primary" };
    case "tenant_admin":
      return { label: "租户超管", type: "success" };
    case "user":
      return { label: "普通用户", type: "info" };
    default:
      return { label: userType || "—", type: "info" };
  }
}

export function formatOperateTime(value: unknown) {
  const n = typeof value === "number" ? value : Number(value);
  if (!Number.isFinite(n) || n <= 0) return "—";
  const ms = n < 1e12 ? n * 1000 : n;
  const formatted = dayjs(ms);
  return formatted.isValid() ? formatted.format("YYYY-MM-DD HH:mm:ss") : "—";
}

export function createColumns(pagination?: TablePaginationInput): TableColumnList {
  return [
    tableIndexColumn(pagination),
    { label: "ID", prop: "id", width: 90 },
    {
      label: "所属租户",
      prop: "tenantName",
      minWidth: 140,
      cellRenderer: ({ row }) => {
        if (!row.tenantId) {
          return (
            <el-tag size="small" type="warning" effect="light">
              {row.tenantName || "平台全局"}
            </el-tag>
          );
        }
        return (
          <span>
            {row.tenantName ? `${row.tenantName} (${row.tenantId})` : row.tenantId}
          </span>
        );
      }
    },
    { label: "操作人", prop: "userName", minWidth: 120 },
    {
      label: "操作身份",
      prop: "userType",
      minWidth: 120,
      cellRenderer: ({ row }) => {
        const meta = userTypeMeta(row.userType);
        return (
          <el-tag size="small" type={meta.type} effect="light">
            {meta.label}
          </el-tag>
        );
      }
    },
    { label: "请求方式", prop: "method", minWidth: 100 },
    { label: "接口地址", prop: "path", minWidth: 160, align: "left" },
    { label: "接口名称", prop: "apiName", minWidth: 160, align: "left" },
    { label: "耗时(ms)", prop: "costMs", minWidth: 100 },
    { label: "UserAgent", prop: "userAgent", minWidth: 100 },
    { label: "Ip地址", prop: "ip", minWidth: 100 },
    {
      label: "状态",
      prop: "status",
      minWidth: 90,
      cellRenderer: ({ row }) => (
        <el-tag type={statusTagType(Number(row.status))}>{row.status}</el-tag>
      )
    },
    { label: "请求参数", prop: "reqBody", align: "left", minWidth: 160 },
    {
      label: "操作时间",
      prop: "createdAt",
      minWidth: 160,
      formatter: ({ createdAt }) => formatOperateTime(createdAt)
    },
    {
      label: "操作",
      fixed: "right",
      width: 120,
      align: "center",
      showOverflowTooltip: false,
      slot: "operation"
    }
  ];
}
