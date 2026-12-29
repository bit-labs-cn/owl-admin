import EntityIcon from "@iconify-icons/ri/group-line";
import { UserGroupStatus } from "./types";
import dayjs from "dayjs";
import type { Ref } from "vue";
import { tableIndexColumn, type TablePaginationInput } from "@bit-labs.cn/owl-ui/ui";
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
      label: "用户组",
      prop: "name",
      className: "owl-cell-title",
      minWidth: 188,
      cellRenderer: ({ row }) => (
        <span class="owl-entity">
          <IconifyIconOffline icon={EntityIcon} />
          <span class="owl-entity-text">
            <strong title={row.name}>{row.name}</strong>
            {row.code && <small title={row.code}>{row.code}</small>}
          </span>
        </span>
      )
    },
    { label: "排序", prop: "sort", minWidth: 70 },
    {
      label: "状态",
      prop: "status",
      cellRenderer: scope => (
        <el-switch
          size={scope.props.size === "small" ? "small" : "default"}
          loading={switchLoadMap.value[scope.index]?.loading}
          v-model={scope.row.status}
          active-value={UserGroupStatus.Enabled}
          inactive-value={UserGroupStatus.Disabled}
          active-text="已启用"
          inactive-text="已停用"
          inline-prompt
          disabled={!hasPerms(ADMIN_PERMS.userGroup.changeStatus)}
          style={switchStyle.value}
          before-change={() => onBeforeStatusChange(scope as any)}
        />
      ),
      minWidth: 90
    },
    { label: "描述", prop: "remark", className: "owl-cell-meta", minWidth: 160 },
    {
      label: "创建时间",
      prop: "createdAt",
      className: "owl-cell-meta",
      minWidth: 160,
      formatter: ({ createdAt }) =>
        dayjs(createdAt).format("YYYY-MM-DD HH:mm:ss")
    },
    { label: "操作", fixed: "right", width: 250, slot: "operation" }
  ];
}
