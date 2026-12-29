import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { positionAPI } from "@bit-labs.cn/owl-admin-ui/api/position";


export function usePositionList() {
  const form = reactive({
    name: "",
    status: ""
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
    setTimeout(() => {
      switchLoadMap.value[index] = Object.assign(
        {},
        switchLoadMap.value[index],
        { loading: false }
      );
      positionAPI.changeStatus(row.id, row.status).then(() => {
        onSearch();
      });
    }, 300);
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const payload = { ...toRaw(form), ...tableSort.params() };
    await runSearch(() => positionAPI.getPositions(payload), res => {
      tableSort.accept(res?.sortableFields);
      applyPageResult(pagination, res as any, dataList);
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
