export enum UserGroupStatus {
  Enabled = 1,
  Disabled = 2
}

export interface UserGroupFormData {
  id?: string;
  name: string;
  code: string;
  sort: number;
  status: number;
  remark: string;
}
