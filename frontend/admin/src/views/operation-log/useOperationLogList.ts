import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { isAllEmpty } from "@pureadmin/utils";
import { getOperationLogsList } from "@bit-labs.cn/owl-admin-ui/api/system";
import {
  applyPageResult,
  useLatestRequest,
  usePaginationHandlers
} from "../latestRequest";

export function useOperationLogList() {
  const form = reactive({
    userName: "",
    path: "",
    method: "",
    status: "" as string | number,
    tenantId: "",
    userType: "",
    createdAt: [] as string[]
  });

  const dataList = ref([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    form.userName = "";
    form.path = "";
    form.method = "";
    form.status = "";
    form.tenantId = "";
    form.userType = "";
    form.createdAt = [];
    pagination.currentPage = 1;
    onSearch();
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const payload: Record<string, unknown> = {
      ...tableSort.params()
    };
    if (!isAllEmpty(form.userName)) payload.userName = form.userName;
    if (!isAllEmpty(form.path)) payload.path = form.path;
    if (!isAllEmpty(form.method)) payload.method = form.method;
    if (!isAllEmpty(form.status)) payload.status = Number(form.status);
    if (!isAllEmpty(form.tenantId)) payload.tenantId = form.tenantId;
    if (!isAllEmpty(form.userType)) payload.userType = form.userType;
    if (form.createdAt && form.createdAt.length === 2) {
      const start = Math.floor(new Date(form.createdAt[0]).getTime() / 1000);
      const end = Math.floor(new Date(form.createdAt[1]).getTime() / 1000);
      payload.createdAt = `${start},${end}`;
    }

    await runSearch(
      () => getOperationLogsList(payload),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      }
    );
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(
    pagination,
    onSearch
  );

  onMounted(() => {
    onSearch();
  });

  return {
    form,
    loading,
    dataList,
    pagination,
    onSearch,
    resetForm,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
