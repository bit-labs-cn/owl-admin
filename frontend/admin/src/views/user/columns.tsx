import dayjs from "dayjs";
import userAvatar from "@bit-labs.cn/owl-ui/assets/user.jpg";
import type { Ref } from "vue";
import { tableIndexColumn, type TablePaginationInput } from "@bit-labs.cn/owl-ui/utils/tableIndexColumn";
import { hasPerms } from "@bit-labs.cn/owl-ui/utils/auth";
import { ADMIN_PERMS } from "../../permissions";

/** 与后端 model.UserSourceLabel 保持一致，来源选项接口返回前先显示中文。 */
function sourceText(source: string | undefined, labels: Record<string, string>) {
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
      reserveSelection: true
    },
    tableIndexColumn(pagination),
    {
      label: "用户头像",
      prop: "avatar",
      cellRenderer: ({ row }) => (
        <el-image
          fit="cover"
          preview-teleported={true}
          src={row.avatar || userAvatar}
          preview-src-list={Array.of(row.avatar || userAvatar)}
          class="w-[24px] h-[24px] rounded-full align-middle"
        />
      ),
      width: 90
    },
    { label: "用户昵称", prop: "nickname", minWidth: 130 },
    { label: "账号", prop: "username", minWidth: 130 },
    {
      label: "角色",
      prop: "roles",
      minWidth: 130,
      cellRenderer: ({ row }) => {
        const roles = row.roles;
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
      minWidth: 130,
      cellRenderer: ({ row }) => {
        const depts = row.depts ?? [];
        if (depts.length === 0) return <span class="text-gray-400">—</span>;
        return depts.map(d => d.name).join("、");
      }
    },
    {
      label: "性别",
      prop: "sex",
      minWidth: 90,
      cellRenderer: ({ row, props }) => (
        <el-tag
          size={props.size}
          type={row.sex === 1 ? "danger" : null}
          effect="plain"
        >
          {row.sex === 1 ? "女" : "男"}
        </el-tag>
      )
    },
    { label: "手机号码", prop: "phone", minWidth: 90 },
    {
      label: "来源",
      prop: "source",
      minWidth: 120,
      cellRenderer: ({ row }) => sourceText(row.source, sourceLabelMap)
    },
    {
      label: "状态",
      prop: "status",
      minWidth: 90,
      cellRenderer: scope => {
        if (scope.row.status === 3) {
          return <el-tag type="warning">待审核</el-tag>;
        }
        return (
          <el-switch
            size={scope.props.size === "small" ? "small" : "default"}
            loading={switchLoadMap.value[scope.index]?.loading}
            v-model={scope.row.status}
            active-value={1}
            inactive-value={2}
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
      minWidth: 90,
      prop: "createTime",
      formatter: ({ createTime }) =>
        dayjs(createTime).format("YYYY-MM-DD HH:mm:ss")
    },
    { label: "操作", fixed: "right", width: 280, slot: "operation" }
  ];
}
