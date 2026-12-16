import { http } from "@bit-labs.cn/owl-ui/utils/http";

export interface DictRow {
  id: string;
  name: string;
  type: string;
  status: string;
  desc: string;
  sort: string;
}

export interface DictItemRow {
  id: string;
  label: string;
  value: string;
  extend: string;
  status: string;
  sort: string;
  dictID: string;
  dictType?: string;
}

class DictAPI {
  /** 获取字典列表（分页） */
  getDicts = (params?: object) => {
    return http.request<ResultTable>(
      "get",
      "/api/v1/dict",
      { params },
      { silentMessage: true }
    );
  };

  /** 获取指定字典的字典项列表 */
  getDictItems = (dictID: string) => {
    return http.request<Result>(
      "get",
      `/api/v1/dict/${dictID}/item`,
      {},
      { silentMessage: true }
    );
  };

  /** 按字典类型获取启用的字典项 */
  getDictItemsByType = (type: string) => {
    return http.request<Result>(
      "get",
      `/api/v1/dict/types/${type}/items`,
      {},
      { silentMessage: true }
    );
  };
}

export const dictAPI = new DictAPI();
