import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { isAllEmpty } from "@pureadmin/utils";
import { getLoginLogsList } from "@bit-labs.cn/owl-admin-ui/api/system";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";

export function useLoginLogList() {
  const form = reactive({
    userName: "",
    ip: "",
    userType: "",
    loginTime: [] as string[]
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
    form.ip = "";
    form.userType = "";
    form.loginTime = [];
    pagination.currentPage = 1;
    onSearch();
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const payload: Record<string, unknown> = {
      ...tableSort.params()
    };
    if (!isAllEmpty(form.userName)) payload.userName = form.userName;
    if (!isAllEmpty(form.ip)) payload.ip = form.ip;
    if (!isAllEmpty(form.userType)) payload.userType = form.userType;
    if (form.loginTime && form.loginTime.length === 2) {
      payload.loginTime = `${form.loginTime[0]},${form.loginTime[1]}`;
    }

    await runSearch(() => getLoginLogsList(payload), res => {
      tableSort.accept(res?.sortableFields);
      applyPageResult(pagination, res as any, dataList);
    });
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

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
