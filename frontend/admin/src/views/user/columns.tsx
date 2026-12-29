import dayjs from "dayjs";
import {
  tableIndexColumn,
  type TablePaginationInput
} from "@bit-labs.cn/owl-ui/ui";
import type { Ref } from "vue";
import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { ADMIN_PERMS } from "../../permissions";

import { UserSex, UserStatus } from "./types";

/** 与后端 model.UserSourceLabel 保持一致，来源选项接口返回前先显示中文。 */
function sourceText(
  source: string | undefined,
  labels: Record<string, string>
) {
  const key = source ?? "";
  if (labels[key]) return labels[key];
  switch (key) {
    case "":
      return "后台添加";
    case "email":
      return "邮箱注册";
    case "phone":
      return "手机号注册";
    case "github":
      return "GitHub";
    case "gitee":
      return "Gitee";
    case "google":
      return "Google";
    case "owl":
      return "统一身份认证";
    default:
      return key;
  }
}

export function createColumns({
  switchLoadMap,
  switchStyle,
  onChange,
  pagination,
  sourceLabelMap = {}
}: {
  switchLoadMap: Ref<Record<number, { loading: boolean }>>;
  switchStyle: Ref<Record<string, string>>;
  onChange: (scope: any) => void;
  pagination?: TablePaginationInput;
  sourceLabelMap?: Record<string, string>;
}): TableColumnList {
  return [
    {
      label: "勾选列",
      type: "selection",
      fixed: "left",
      width: 44,
      reserveSelection: true
    },
    tableIndexColumn(pagination, 56),
    {
      label: "用户",
      prop: "nickname",
      className: "owl-cell-title",
      minWidth: 180,
      cellRenderer: ({ row }) => (
        <span class="user-name">
          {row.avatar ? (
            <el-image
              fit="cover"
              preview-teleported={true}
              src={row.avatar}
              preview-src-list={[row.avatar]}
              class="user-avatar"
            />
          ) : (
            <span aria-hidden="true" class="user-initial">
              {Array.from(String(row.nickname || row.username || "用"))[0]}
            </span>
          )}
          <span class="owl-entity-text">
            <strong title={row.nickname}>{row.nickname || row.username || "—"}</strong>
            {row.nickname && row.username && <small title={row.username}>{row.username}</small>}
          </span>
        </span>
      )
    },
    {
      label: "角色",
      prop: "roles",
      minWidth: 100,
      cellRenderer: ({ row }) => {
        const roles = row.roles ?? [];
        if (roles.length === 0) {
          return <el-tag type="info">未分配角色</el-tag>;
        }
        return (
          <>
            {roles.map((role, index) => (
              <span>
                <el-tag>{role.name}</el-tag>
                {index !== roles.length - 1 && " "}
              </span>
            ))}
          </>
        );
      }
    },
    {
      label: "部门",
      prop: "depts",
      minWidth: 92,
      showOverflowTooltip: true,
      cellRenderer: ({ row }) => {
        const depts = row.depts ?? [];
        if (depts.length === 0) return <span class="text-gray-400">—</span>;
        return depts.map(d => d.name).join("、");
      }
    },
    {
      label: "性别",
      prop: "sex",
      width: 60,
      cellRenderer: ({ row }) => (row.sex === UserSex.Female ? "女" : "男")
    },
    { label: "手机号码", prop: "phone", minWidth: 124 },
    {
      label: "来源",
      prop: "source",
      minWidth: 86,
      cellRenderer: ({ row }) => sourceText(row.source, sourceLabelMap)
    },
    {
      label: "状态",
      prop: "status",
      minWidth: 86,
      cellRenderer: scope => {
        if (scope.row.status === UserStatus.Pending) {
          return <el-tag type="warning">待审核</el-tag>;
        }
        return (
          <el-switch
            size={scope.props.size === "small" ? "small" : "default"}
            loading={switchLoadMap.value[scope.index]?.loading}
            v-model={scope.row.status}
            active-value={UserStatus.Enabled}
            inactive-value={UserStatus.Disabled}
            active-text="已启用"
            inactive-text="已停用"
            inline-prompt
            disabled={!hasPerms(ADMIN_PERMS.user.changeStatus)}
            style={switchStyle.value}
            onChange={() => onChange(scope as any)}
          />
        );
      }
    },
    {
      label: "创建时间",
      minWidth: 154,
      prop: "createdAt",
      className: "owl-cell-meta",
      cellRenderer: ({ row }) => row.createdAt ? (
        <time title={dayjs(row.createdAt).format("YYYY-MM-DD HH:mm:ss")}>
          {dayjs(row.createdAt).format("YYYY-MM-DD HH:mm")}
        </time>
      ) : "—"
    },
    { label: "操作", fixed: "right", width: 221, slot: "operation" }
  ];
}
