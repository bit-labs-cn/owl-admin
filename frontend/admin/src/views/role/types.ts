export enum RoleStatus {
  Enabled = 1,
  Disabled = 0
}

export interface RoleFormData {
  id: string;
  name: string;
  code: string;
  remark: string;
}

export const DATA_SCOPE_ALL = 1;
export const DATA_SCOPE_CUSTOM = 2;

export const dataScopeOptions = [
  { value: 1, label: "全部数据" },
  { value: 2, label: "自定义部门" },
  { value: 3, label: "本部门" },
  { value: 4, label: "本部门及下级" },
  { value: 5, label: "仅本人" }
];
