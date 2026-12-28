export enum DepartmentStatus {
  Disabled = 0,
  Enabled = 1
}

export interface DeptFormData {
  id: string;
  higherDeptOptions: Record<string, unknown>[];
  parentId: string;
  name: string;
  principal: string;
  phone: string;
  email: string;
  sort: number;
  status: DepartmentStatus;
  description: string;
}
