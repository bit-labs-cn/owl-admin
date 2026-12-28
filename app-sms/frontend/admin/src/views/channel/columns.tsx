import {
  tableIndexColumn,
  type TablePaginationInput
} from "@bit-labs.cn/owl-ui/ui";
import type { TableColumnList } from "@pureadmin/table";

export function createChannelColumns(
  pagination?: TablePaginationInput
): TableColumnList {
  return [
    tableIndexColumn(pagination),
    { label: "通道名称", prop: "name", minWidth: 150 },
    { label: "策略", prop: "strategy", slot: "strategy", width: 100 },
    {
      label: "关联服务商",
      slot: "providers",
      minWidth: 120,
      showOverflowTooltip: true
    },
    { label: "重试", prop: "retryCount", width: 80 },
    { label: "间隔(秒)", prop: "retryInterval", width: 90 },
    { label: "启用", prop: "isEnabled", slot: "isEnabled", width: 80 },
    { label: "操作", fixed: "right", width: 160, slot: "operation" }
  ];
}
