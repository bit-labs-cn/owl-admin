import {
  tableIndexColumn,
  type TablePaginationInput
} from "@bit-labs.cn/owl-ui/ui";

enum DictionaryStatus {
  Disabled = 0,
  Enabled = 1
}

function statusLabel(status: number) {
  const enabled = Number(status) === DictionaryStatus.Enabled;
  return (
    <span class={["owl-status", { "is-enabled": enabled }]}>
      {enabled ? "启用" : "禁用"}
    </span>
  );
}

export function createDictColumns({
  pagination
}: {
  pagination?: TablePaginationInput;
}): TableColumnList {
  return [
    tableIndexColumn(pagination),
    { label: "字典名称", prop: "name", className: "owl-cell-title", minWidth: 90, align: "left" },
    { label: "字典类型", prop: "type", className: "owl-cell-meta", minWidth: 105, align: "left" },
    {
      label: "状态",
      prop: "status",
      width: 86,
      cellRenderer: ({ row }) => statusLabel(row.status)
    },
    { label: "描述", prop: "desc", className: "owl-cell-meta", minWidth: 105, align: "left" },
    { label: "排序", prop: "sort", width: 60 }
  ];
}

export function createDictItemColumns(): TableColumnList {
  return [
    tableIndexColumn(),
    { label: "名称", prop: "label", className: "owl-cell-title", minWidth: 80 },
    { label: "字典值", prop: "value", className: "owl-cell-meta", minWidth: 72 },
    {
      label: "扩展值",
      prop: "extend",
      minWidth: 80,
      formatter: ({ extend }) => extend || "-"
    },
    {
      label: "状态",
      prop: "status",
      width: 82,
      cellRenderer: ({ row }) => statusLabel(row.status)
    },
    { label: "排序", prop: "sort", width: 60 }
  ];
}
