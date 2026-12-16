export interface TenantFormData {
  isEdit?: boolean;
  code: string;
  name: string;
  status: number;
  isPlatform?: boolean;
  contactName: string;
  contactPhone: string;
  remark: string;
  adminMode: "create" | "existing";
  adminUserId?: string;
  adminUsername: string;
  adminPassword: string;
}
