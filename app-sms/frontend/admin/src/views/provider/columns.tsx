import { tableIndexColumn, type TablePaginationInput } from "@bit-labs.cn/owl-ui/utils/tableIndexColumn";
import type { TableColumnList } from "@pureadmin/table";

export function createProviderColumns(pagination?: TablePaginationInput): TableColumnList {
  return [
    tableIndexColumn(pagination),
    { label: "ID", prop: "id", width: 80 },
    { label: "名称", prop: "name", minWidth: 140 },
    { label: "编码", prop: "code", width: 120 },
    { label: "启用", prop: "isEnabled", width: 80, slot: "isEnabled" },
    { label: "备注", prop: "remark", minWidth: 150, showOverflowTooltip: true },
    { label: "创建时间", prop: "createdAt", minWidth: 170 },
    { label: "操作", fixed: "right", width: 160, slot: "operation" }
  ];
}
