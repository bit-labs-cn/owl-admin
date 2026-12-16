export interface TenantManagerFormData {
  mode: "existing" | "create";
  userId: string;
  username: string;
  password: string;
  nickname: string;
  phone: string;
  email: string;
  tenantCodes: string[];
  status: number;
  remark: string;
}
