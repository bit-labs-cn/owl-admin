import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { appVersionAPI } from "@bit-labs.cn/owl-admin-ui/api/app-version";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";

export function useAppVersionList() {
  const form = reactive({
    version: "",
    apkType: "" as number | string,
    status: "" as number | string
  });

  const dataList = ref([]);
  const loading = ref(true);
  const switchLoadMap = ref<Record<number, { loading: boolean }>>({});
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  function onChange({ row, index }) {
    switchLoadMap.value[index] = Object.assign({}, switchLoadMap.value[index], {
      loading: true
    });
    appVersionAPI
      .changeStatus(row.id, row.status)
      .then(() => {
        onSearch();
      })
      .finally(() => {
        switchLoadMap.value[index] = Object.assign(
          {},
          switchLoadMap.value[index],
          { loading: false }
        );
      });
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const raw = toRaw(form);
    const payload: Record<string, unknown> = {
      ...tableSort.params()
    };
    if (raw.version) payload.version = raw.version;
    if (raw.apkType !== "" && raw.apkType != null) payload.apkType = raw.apkType;
    if (raw.status !== "" && raw.status != null) payload.status = raw.status;
    await runSearch(() => appVersionAPI.getList(payload), res => {
      tableSort.accept(res?.sortableFields);
      applyPageResult(pagination, res as any, dataList, (row: Record<string, unknown>) => ({
        ...row,
        status: row.status == null ? 1 : row.status
      }));
    });
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    pagination.currentPage = 1;
    onSearch();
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
    switchLoadMap,
    onSearch,
    resetForm,
    onChange,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
