import EntityIcon from "@iconify-icons/ri/shield-user-line";
import { RoleStatus } from "./types";
import dayjs from "dayjs";
import type { Ref } from "vue";
import {
  tableIndexColumn,
  type TablePaginationInput
} from "@bit-labs.cn/owl-ui/ui";
import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { ADMIN_PERMS } from "../../permissions";
import { DATA_SCOPE_CUSTOM } from "./types";

function formatDataScope(row: {
  dataScope?: number;
  dataScopeName?: string;
  scopeDepts?: { name?: string }[];
}) {
  const name = row.dataScopeName || "全部数据";
  if (row.dataScope !== DATA_SCOPE_CUSTOM) {
    return name;
  }
  const depts = (row.scopeDepts ?? []).map(dept => dept.name).filter(Boolean);
  if (!depts.length) {
    return `${name}（未选部门）`;
  }
  return `${name}：${depts.join("、")}`;
}

export function createColumns({
  switchLoadMap,
  switchStyle,
  onChange,
  pagination
}: {
  switchLoadMap: Ref<Record<number, { loading: boolean }>>;
  switchStyle: Ref<Record<string, string>>;
  onChange: (scope: any) => void;
  pagination?: TablePaginationInput;
}): TableColumnList {
  return [
    tableIndexColumn(pagination),
    {
      label: "角色",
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
    {
      label: "数据范围",
      prop: "dataScopeName",
      minWidth: 180,
      formatter: row => formatDataScope(row)
    },
    {
      label: "状态",
      prop: "status",
      cellRenderer: scope => (
        <el-switch
          size={scope.props.size === "small" ? "small" : "default"}
          loading={switchLoadMap.value[scope.index]?.loading}
          v-model={scope.row.status}
          active-value={RoleStatus.Enabled}
          inactive-value={RoleStatus.Disabled}
          active-text="已启用"
          inactive-text="已停用"
          inline-prompt
          disabled={!hasPerms(ADMIN_PERMS.role.changeStatus)}
          style={switchStyle.value}
          onChange={() => onChange(scope as any)}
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
    {
      label: "操作",
      fixed: "right",
      width: 244,
      align: "left",
      showOverflowTooltip: false,
      slot: "operation"
    }
  ];
}
