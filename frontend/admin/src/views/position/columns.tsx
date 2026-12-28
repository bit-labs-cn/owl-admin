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
  onChange,
  pagination
}: {
  switchLoadMap: Ref<Record<number, { loading: boolean }>>;
  onChange: (scope: any) => void;
  pagination?: TablePaginationInput;
}): TableColumnList {
  return [
    tableIndexColumn(pagination),
    { label: "岗位名称", prop: "name", className: "owl-cell-title", minWidth: 160 },
    { label: "备注", prop: "remark", className: "owl-cell-meta", align: "left", minWidth: 200 },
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
          inactive-value={0}
          active-text="已启用"
          inactive-text="已停用"
          inline-prompt
          disabled={!hasPerms(ADMIN_PERMS.position.changeStatus)}
          onChange={() => onChange(scope as any)}
        />
      )
    },
    {
      label: "创建时间",
      prop: "createdAt", className: "owl-cell-meta",
      minWidth: 160,
      formatter: ({ createdAt }) =>
        dayjs(createdAt).format("YYYY-MM-DD HH:mm:ss")
    },
    { label: "操作", fixed: "right", width: 220, slot: "operation" }
  ];
}
