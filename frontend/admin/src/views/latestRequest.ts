import { useTableSort } from "@bit-labs.cn/owl-ui/table-sort";
import { getCurrentScope, onScopeDispose, type Ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";

export interface PageResultShape<T = unknown> {
  data?: { list?: T[] } | T[];
  total?: number;
  pageSize?: number;
  currentPage?: number;
}

export interface LatestRequestOptions {
  silentLoading?: boolean;
  onError?: (error: unknown) => void;
}

/** 仅允许最新一次有效请求写回结果、异常与 loading 状态，并在作用域销毁后丢弃迟到响应。 */
export function useLatestRequest(loading: Ref<boolean>) {
  let sequence = 0;
  let disposed = false;

  if (getCurrentScope()) {
    onScopeDispose(() => {
      disposed = true;
      sequence++;
    });
  }

  return async function run<T>(
    load: () => Promise<T>,
    apply: (result: T) => void | Promise<void>,
    options?: LatestRequestOptions
  ) {
    const current = ++sequence;
    if (!options?.silentLoading) {
      loading.value = true;
    }
    try {
      const result = await load();
      if (!disposed && current === sequence) {
        await apply(result);
      }
    } catch (error) {
      if (!disposed && current === sequence) {
        if (options?.onError) {
          options.onError(error);
        } else {
          throw error;
        }
      }
    } finally {
      if (!disposed && current === sequence) {
        loading.value = false;
      }
    }
  };
}

/** 将后端分页响应统一应用到 dataList 与 pagination。 */
export function applyPageResult<T>(
  pagination: PaginationProps,
  res: PageResultShape<T> | undefined | null,
  dataList?: Ref<T[]>,
  mapRow?: (row: T) => T
) {
  if (dataList) {
    const raw = res?.data;
    const list = Array.isArray(raw) ? raw : (raw?.list ?? []);
    dataList.value = mapRow ? list.map(mapRow) : list;
  }
  pagination.total = res?.total ?? 0;
  pagination.pageSize = res?.pageSize ?? pagination.pageSize;
  pagination.currentPage = res?.currentPage ?? pagination.currentPage;
}

/** 生成标准的分页页码 / 页容量切换处理器。 */
export function usePaginationHandlers(pagination: PaginationProps, onSearch: () => unknown) {
  function handleSizeChange(val: number) {
    pagination.pageSize = val;
    pagination.currentPage = 1;
    void onSearch();
  }

  function handleCurrentChange(val: number) {
    pagination.currentPage = val;
    void onSearch();
  }

  const tableSort = useTableSort(pagination, onSearch);
  return { tableSort, handleSizeChange, handleCurrentChange };
}
