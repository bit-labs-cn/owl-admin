import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface UserGroupOption {
  id: string;
  name: string;
}

export interface AdminUserRow {
  id?: string | number;
  username?: string;
  nickname?: string;
  phone?: string;
}

class UserGroupAPI {
  /** 获取所有启用的用户组（id + name） */
  getOptions = () => {
    return http.request<Result>("get", "/api/v1/user-groups-options", {}, { silentMessage: true });
  };

  /** 分页获取用户组下的用户 */
  getUsersByGroupId = (id: string, params?: object) => {
    return http.request<ResultTable>("get", `/api/v1/user-groups/${id}/users`, { params }, { silentMessage: true });
  };
}

export const userGroupAPI = new UserGroupAPI();
