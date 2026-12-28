import {
  tableIndexColumn,
  type TablePaginationInput
} from "@bit-labs.cn/owl-ui/ui";
import type { TableColumnList } from "@pureadmin/table";

export function createMessageColumns(
  pagination?: TablePaginationInput
): TableColumnList {
  return [
    tableIndexColumn(pagination),
    {
      label: "批次号",
      prop: "batchNo",
      minWidth: 200,
      showOverflowTooltip: true
    },
    { label: "手机号", prop: "phone", width: 130 },
    { label: "模板", prop: "templateCode", minWidth: 110 },
    { label: "状态", prop: "status", slot: "status", width: 90 },
    { label: "费用", prop: "cost", width: 80 },
    { label: "服务商", prop: "providerCode", minWidth: 100 },
    { label: "时间", prop: "createdAt", minWidth: 170 },
    {
      label: "操作",
      fixed: "right",
      width: 220,
      minWidth: 220,
      slot: "operation"
    }
  ];
}
