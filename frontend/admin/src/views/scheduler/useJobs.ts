import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { onActivated, onMounted, reactive, ref, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { getSchedulerJobs } from "@bit-labs.cn/owl-admin-ui/api/scheduler";
import type { SchedulerJobRow } from "./types";

export function useJobs() {
  const form = reactive({
    name: "",
    ownerApp: "",
    source: "" as number | string,
    status: "" as number | string
  });

  const dataList = ref<SchedulerJobRow[]>([]);
  const loading = ref(true);
  const switchLoadMap = ref<Record<number, { loading: boolean }>>({});
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  function buildParams() {
    const raw = toRaw(form);
    const params: Record<string, unknown> = {
      ...tableSort.params()
    };
    if (raw.name) params.name = raw.name.trim();
    if (raw.ownerApp) params.ownerApp = raw.ownerApp.trim();
    if (raw.source !== "" && raw.source != null) params.source = Number(raw.source);
    if (raw.status !== "" && raw.status != null) params.status = String(raw.status);
    return params;
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch(silent = false) {
    await runSearch(
      () => getSchedulerJobs(buildParams()),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res, dataList);
      },
      { silentLoading: silent }
    );
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    form.name = "";
    form.ownerApp = "";
    form.source = "";
    form.status = "";
    pagination.currentPage = 1;
    onSearch();
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  onMounted(() => onSearch());
  onActivated(() => onSearch(true));

  return {
    form,
    loading,
    dataList,
    switchLoadMap,
    pagination,
    onSearch,
    resetForm,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
