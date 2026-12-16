import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface TenantItem {
  code: string;
  name: string;
  status: number;
  isPlatform: boolean;
  contactName?: string;
  contactPhone?: string;
  remark?: string;
  adminUserId?: string;
  adminUsername?: string;
  adminNickname?: string;
  adminCount?: number;
  createdAt?: string;
  updatedAt?: string;
}

export interface SetTenantAdminPayload {
  userId?: string;
  username?: string;
  password?: string;
}

export interface TenantMemberItem {
  id: string;
  tenantId: string;
  userId: string;
  username: string;
  nickname?: string;
  phone?: string;
  email?: string;
  status: number;
  isAdmin: boolean;
}

export interface CreateTenantPayload {
  code: string;
  name: string;
  status?: number;
  contactName?: string;
  contactPhone?: string;
  remark?: string;
  adminUserId?: string;
  adminUsername?: string;
  adminPassword?: string;
}

export interface UpdateTenantPayload {
  code: string;
  name: string;
  status?: number;
  contactName?: string;
  contactPhone?: string;
  remark?: string;
}

export interface UpsertTenantMemberPayload {
  userId: string;
  isAdmin: boolean;
  status: number;
}

class TenantAPI {
  /** 获取租户分页列表 */
  getTenants = (params?: object) => {
    return http.request<ResultTable>(
      "get",
      "/api/v1/tenants",
      { params },
      { silentMessage: true }
    );
  };

  /** 获取租户详情 */
  getTenantDetail = (code: string) => {
    return http.request<Result>(
      "get",
      `/api/v1/tenants/${encodeURIComponent(code)}`,
      {},
      { silentMessage: true }
    );
  };

  /** 创建租户 */
  createTenant = (data: CreateTenantPayload) => {
    return http.request<Result>("post", "/api/v1/tenants", { data });
  };

  /** 更新租户 */
  updateTenant = (code: string, data: UpdateTenantPayload) => {
    return http.request<Result>(
      "put",
      `/api/v1/tenants/${encodeURIComponent(code)}`,
      { data }
    );
  };

  /** 删除租户 */
  deleteTenant = (code: string) => {
    return http.request<Result>(
      "delete",
      `/api/v1/tenants/${encodeURIComponent(code)}`
    );
  };

  /** 启停租户 */
  changeStatus = (code: string, status: number) => {
    return http.request<Result>(
      "put",
      `/api/v1/tenants/${encodeURIComponent(code)}/status`,
      { data: { code, status } }
    );
  };

  /** 获取租户成员分页列表 */
  getTenantMembers = (tenantCode: string, params?: object) => {
    return http.request<ResultTable>(
      "get",
      `/api/v1/tenants/${encodeURIComponent(tenantCode)}/users`,
      { params },
      { silentMessage: true }
    );
  };

  /** 添加或更新租户成员 */
  upsertTenantMember = (
    tenantCode: string,
    data: UpsertTenantMemberPayload
  ) => {
    return http.request<Result>(
      "post",
      `/api/v1/tenants/${encodeURIComponent(tenantCode)}/users`,
      { data }
    );
  };

  /** 移除租户成员 */
  removeTenantMember = (tenantCode: string, userId: string) => {
    return http.request<Result>(
      "delete",
      `/api/v1/tenants/${encodeURIComponent(tenantCode)}/users/${userId}`
    );
  };

  /** 指定或更换租户超级管理员 */
  setTenantAdmin = (tenantCode: string, data: SetTenantAdminPayload) => {
    return http.request<Result>(
      "put",
      `/api/v1/tenants/${encodeURIComponent(tenantCode)}/admin`,
      { data }
    );
  };
}

export const tenantAPI = new TenantAPI();

export interface TenantManagerTenantItem {
  tenantCode: string;
  tenantName: string;
  status: number;
  remark?: string;
  updatedAt?: string;
}

export interface TenantManagerGrantView {
  userId: string;
  username: string;
  nickname?: string;
  phone?: string;
  email?: string;
  userStatus: number;
  status: number;
  remark?: string;
  tenantCodes: string[];
  tenants: TenantManagerTenantItem[];
  updatedAt?: string;
}

export interface SaveTenantManagerPayload {
  userId?: string;
  username?: string;
  password?: string;
  nickname?: string;
  phone?: string;
  email?: string;
  tenantCodes: string[];
  status?: number;
  remark?: string;
}

export interface UpdateTenantManagerPayload {
  tenantCodes: string[];
  status?: number;
  remark?: string;
}

export interface TenantManagerOptionTenant {
  code: string;
  name: string;
  isPlatform?: boolean;
}

class TenantManagerAPI {
  /** 获取跨租户组织授权列表 */
  getManagers = (params?: object) => {
    return http.request<ResultTable>(
      "get",
      "/api/v1/tenant-managers",
      { params },
      { silentMessage: true }
    );
  };

  /** 获取可分配组织选项 */
  getOptions = () => {
    return http.request<Result<{ tenants: TenantManagerOptionTenant[] }>>(
      "get",
      "/api/v1/tenant-managers/options",
      {},
      { silentMessage: true }
    );
  };

  /** 分配组织权限（支持已有用户或新建全局运维账号） */
  saveManager = (data: SaveTenantManagerPayload) => {
    return http.request<Result>("post", "/api/v1/tenant-managers", { data });
  };

  /** 更新用户的可管理组织列表 */
  updateManager = (userId: string, data: UpdateTenantManagerPayload) => {
    return http.request<Result>(
      "put",
      `/api/v1/tenant-managers/${encodeURIComponent(userId)}`,
      { data }
    );
  };

  /** 启停组织授权 */
  changeStatus = (userId: string, status: number, tenantCode?: string) => {
    return http.request<Result>(
      "put",
      `/api/v1/tenant-managers/${encodeURIComponent(userId)}/status`,
      { data: { status, ...(tenantCode ? { tenantCode } : {}) } }
    );
  };

  /** 撤销用户的组织管理权限 */
  deleteManager = (userId: string, tenantCode?: string) => {
    return http.request<Result>(
      "delete",
      `/api/v1/tenant-managers/${encodeURIComponent(userId)}`,
      tenantCode ? { params: { tenantCode } } : {}
    );
  };
}

export const tenantManagerAPI = new TenantManagerAPI();
