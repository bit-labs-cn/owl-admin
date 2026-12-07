import { tableIndexColumn, type TablePaginationInput } from "@bit-labs.cn/owl-ui/utils/tableIndexColumn";
import type { TableColumnList } from "@pureadmin/table";

export function createTemplateColumns(pagination?: TablePaginationInput): TableColumnList {
  return [
    tableIndexColumn(pagination),
    { label: "ID", prop: "id", width: 70 },
    { label: "名称", prop: "name", minWidth: 130 },
    { label: "编码", prop: "code", width: 120 },
    { label: "内容", prop: "content", minWidth: 200, showOverflowTooltip: true },
    { label: "分类", prop: "category", slot: "category", width: 80 },
    { label: "状态", prop: "status", slot: "status", width: 80 },
    { label: "操作", fixed: "right", width: 160, slot: "operation" }
  ];
}
