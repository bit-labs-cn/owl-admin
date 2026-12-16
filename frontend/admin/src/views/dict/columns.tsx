import type { ComputedRef } from "vue";
import {
  tableIndexColumn,
  type TablePaginationInput
} from "@bit-labs.cn/owl-ui/utils/tableIndexColumn";

export function createDictColumns({
  pagination,
  tagStyle
}: {
  pagination?: TablePaginationInput;
  tagStyle: ComputedRef<(status: number) => Record<string, string>>;
}): TableColumnList {
  return [
    tableIndexColumn(pagination),
    { label: "字典名称", prop: "name", minWidth: 90, align: "left" },
    { label: "字典类型", prop: "type", minWidth: 105, align: "left" },
    {
      label: "状态",
      prop: "status",
      width: 72,
      cellRenderer: ({ row, props }) => {
        const enabled = Number(row.status) === 1;
        return (
          <el-tag size={props.size} style={tagStyle.value(enabled ? 1 : 0)}>
            {enabled ? "启用" : "禁用"}
          </el-tag>
        );
      }
    },
    { label: "描述", prop: "desc", minWidth: 105, align: "left" },
    { label: "排序", prop: "sort", width: 60 }
  ];
}

export function createDictItemColumns({
  tagStyle
}: {
  tagStyle: ComputedRef<(status: number) => Record<string, string>>;
}): TableColumnList {
  return [
    tableIndexColumn(),
    { label: "名称", prop: "label", minWidth: 80 },
    { label: "字典值", prop: "value", minWidth: 72 },
    {
      label: "扩展值",
      prop: "extend",
      minWidth: 80,
      formatter: ({ extend }) => extend || "-"
    },
    {
      label: "启用状态",
      prop: "status",
      width: 82,
      cellRenderer: ({ row, props }) => {
        const enabled = Number(row.status) === 1;
        return (
          <el-tag size={props.size} style={tagStyle.value(enabled ? 1 : 0)}>
            {enabled ? "启用" : "禁用"}
          </el-tag>
        );
      }
    },
    { label: "排序", prop: "sort", width: 60 }
  ];
}
