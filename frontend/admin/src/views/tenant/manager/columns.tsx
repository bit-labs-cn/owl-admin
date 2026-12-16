import dayjs from "dayjs";
import type { Ref, CSSProperties } from "vue";
import { ElTag } from "element-plus";
import type { TenantManagerGrantView } from "@bit-labs.cn/owl-admin-ui/api/tenant";
import {
  tableIndexColumn,
  type TablePaginationInput
} from "@bit-labs.cn/owl-ui/utils/tableIndexColumn";

interface CreateColumnsOptions {
  switchLoadMap: Ref<Record<string, boolean>>;
  switchStyle: Ref<CSSProperties>;
  onBeforeStatusChange: (
    row: TenantManagerGrantView
  ) => () => Promise<boolean>;
  pagination?: TablePaginationInput;
}

export function createColumns({
  switchLoadMap,
  switchStyle,
  onBeforeStatusChange,
  pagination
}: CreateColumnsOptions): TableColumnList {
  return [
    tableIndexColumn(pagination),
    {
      label: "登录账号",
      prop: "username",
      minWidth: 140
    },
    {
      label: "用户昵称",
      prop: "nickname",
      minWidth: 130,
      formatter: ({ nickname }) => nickname || "-"
    },
    {
      label: "联系方式",
      prop: "phone",
      minWidth: 140,
      formatter: ({ phone, email }) => phone || email || "-"
    },
    {
      label: "可管理组织（切入即超管）",
      prop: "tenants",
      minWidth: 260,
      showOverflowTooltip: false,
      cellRenderer: ({ row }) => {
        const list = row.tenants ?? [];
        if (!list.length) return "-";
        return (
          <div class="flex flex-wrap gap-1 justify-center">
            {list.map(item => (
              <el-tag
                key={item.tenantCode}
                size="small"
                type={item.status === 1 ? "primary" : "info"}
                effect="light"
              >
                {item.tenantName} ({item.tenantCode})
              </el-tag>
            ))}
          </div>
        );
      }
    },
    {
      label: "授权状态",
      prop: "status",
      minWidth: 100,
      cellRenderer: scope => (
        <el-switch
          v-model={scope.row.status}
          active-value={1}
          inactive-value={2}
          active-text="已启用"
          inactive-text="已停用"
          inline-prompt
          style={switchStyle.value}
          loading={switchLoadMap.value[scope.row.userId]}
          before-change={onBeforeStatusChange(scope.row)}
        />
      )
    },
    {
      label: "备注",
      prop: "remark",
      minWidth: 160,
      formatter: ({ remark }) => remark || "-"
    },
    {
      label: "最近更新时间",
      prop: "updatedAt",
      minWidth: 170,
      formatter: ({ updatedAt }) =>
        updatedAt ? dayjs(updatedAt).format("YYYY-MM-DD HH:mm:ss") : "-"
    },
    {
      label: "操作",
      fixed: "right",
      width: 190,
      slot: "operation"
    }
  ];
}
