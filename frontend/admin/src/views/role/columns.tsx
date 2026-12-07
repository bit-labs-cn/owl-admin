import dayjs from "dayjs";
import type { Ref } from "vue";
import { tableIndexColumn, type TablePaginationInput } from "@bit-labs.cn/owl-ui/utils/tableIndexColumn";
import { hasPerms } from "@bit-labs.cn/owl-ui/utils/auth";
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
    { label: "角色名称", prop: "name" },
    { label: "角色标识", prop: "code" },
    {
      label: "数据范围",
      prop: "dataScopeName",
      minWidth: 180,
      formatter: row => formatDataScope(row)
    },
    {
      label: "状态",
      cellRenderer: scope => (
        <el-switch
          size={scope.props.size === "small" ? "small" : "default"}
          loading={switchLoadMap.value[scope.index]?.loading}
          v-model={scope.row.status}
          active-value={1}
          inactive-value={0}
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
    { label: "描述", prop: "remark", minWidth: 160 },
    {
      label: "创建时间",
      prop: "createdAt",
      minWidth: 160,
      formatter: ({ createdAt }) =>
        dayjs(createdAt).format("YYYY-MM-DD HH:mm:ss")
    },
    {
      label: "操作",
      fixed: "right",
      width: 300,
      minWidth: 300,
      align: "center",
      showOverflowTooltip: false,
      slot: "operation"
    }
  ];
}
