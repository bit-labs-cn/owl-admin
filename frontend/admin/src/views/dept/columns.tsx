import { h } from "vue";
import dayjs from "dayjs";
import { DepartmentStatus } from "./types";
import { useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import Folder from "@iconify-icons/ri/folder-3-line";
import Building from "@iconify-icons/ri/building-4-line";

export function createColumns(): TableColumnList {
  const buildingIcon = useRenderIcon(Building);
  const folderIcon = useRenderIcon(Folder);
  return [
    { type: "index", label: "序号", width: 62, align: "center" },
    {
      label: "部门名称",
      prop: "name",
      minWidth: 245,
      align: "left",
      cellRenderer: ({ row }) => {
        const Icon = row.parentId === "0" ? buildingIcon : folderIcon;
        return (
          <span
            class={["owl-tree-label", { "is-parent": row.children?.length }]}
          >
            {h(Icon)}
            {row.name}
          </span>
        );
      }
    },
    {
      label: "排序",
      prop: "sort",
      minWidth: 88
    },
    {
      label: "状态",
      prop: "status",
      minWidth: 100,
      cellRenderer: ({ row }) => {
        const enabled = row.status === DepartmentStatus.Enabled;
        return (
          <span class={["owl-status", { "is-enabled": enabled }]}>
            {enabled ? "启用" : "停用"}
          </span>
        );
      }
    },
    {
      label: "创建时间",
      minWidth: 162,
      prop: "createTime",
      formatter: ({ createTime }) =>
        dayjs(createTime).format("YYYY-MM-DD HH:mm:ss")
    },
    {
      label: "备注",
      prop: "description",
      minWidth: 144
    },
    {
      label: "操作",
      fixed: "right",
      width: 308,
      slot: "operation"
    }
  ];
}
