import dayjs from "dayjs";
import type { Ref } from "vue";
import {
  tableIndexColumn,
  type TablePaginationInput
} from "@bit-labs.cn/owl-ui/ui";
import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { ADMIN_PERMS } from "../../permissions";

export function createColumns({
  switchLoadMap,
  switchStyle,
  onBeforeStatusChange,
  pagination
}: {
  switchLoadMap: Ref<Record<number, { loading: boolean }>>;
  switchStyle: Ref<Record<string, string>>;
  onBeforeStatusChange: (scope: any) => Promise<boolean>;
  pagination?: TablePaginationInput;
}): TableColumnList {
  return [
    tableIndexColumn(pagination),
    {
      label: "租户编码",
      prop: "code", className: "owl-cell-meta",
      minWidth: 140,
      cellRenderer: ({ row }) => (
        <div class="flex items-center justify-center gap-1">
          <span>{row.code}</span>
          {row.isPlatform ? (
            <el-tag type="warning" size="small" effect="light">
              平台
            </el-tag>
          ) : null}
        </div>
      )
    },
    { label: "租户名称", prop: "name", className: "owl-cell-title", minWidth: 160 },
    {
      label: "租户超级管理员",
      prop: "adminUsername",
      minWidth: 170,
      cellRenderer: ({ row }) => {
        if (!row.adminUsername) {
          return (
            <el-tag type="danger" size="small" effect="light">
              未指定
            </el-tag>
          );
        }
        const label = row.adminNickname
          ? `${row.adminNickname} (${row.adminUsername})`
          : row.adminUsername;
        return (
          <div class="flex items-center justify-center gap-1">
            <span>{label}</span>
            {row.adminCount > 1 ? (
              <el-tag type="info" size="small" effect="plain">
                +{row.adminCount - 1}
              </el-tag>
            ) : null}
          </div>
        );
      }
    },
    {
      label: "联系人",
      prop: "contactName",
      minWidth: 110,
      formatter: ({ contactName }) => contactName || "-"
    },
    {
      label: "联系电话",
      prop: "contactPhone",
      minWidth: 130,
      formatter: ({ contactPhone }) => contactPhone || "-"
    },
    {
      label: "状态",
      prop: "status",
      minWidth: 100,
      cellRenderer: scope => (
        <el-switch
          size={scope.props.size === "small" ? "small" : "default"}
          loading={switchLoadMap.value[scope.index]?.loading}
          v-model={scope.row.status}
          active-value={1}
          inactive-value={2}
          active-text="已启用"
          inactive-text="已停用"
          inline-prompt
          disabled={
            scope.row.isPlatform || !hasPerms(ADMIN_PERMS.tenant.changeStatus)
          }
          style={switchStyle.value}
          before-change={() => onBeforeStatusChange(scope as any)}
        />
      )
    },
    {
      label: "备注",
      prop: "remark", className: "owl-cell-meta",
      align: "left",
      minWidth: 180,
      showOverflowTooltip: true,
      formatter: ({ remark }) => remark || "-"
    },
    {
      label: "创建时间",
      prop: "createdAt", className: "owl-cell-meta",
      minWidth: 170,
      formatter: ({ createdAt }) =>
        createdAt ? dayjs(createdAt).format("YYYY-MM-DD HH:mm:ss") : "-"
    },
    { label: "操作", fixed: "right", width: 320, slot: "operation" }
  ];
}
