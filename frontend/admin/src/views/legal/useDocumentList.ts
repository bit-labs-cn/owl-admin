import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { legalAPI } from "@bit-labs.cn/owl-admin-ui/api/legal";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import type { LegalDocumentRow } from "./types";

export function useDocumentList() {
  const form = reactive({
    name: "",
    kind: "",
    status: ""
  });
  const dataList = ref<LegalDocumentRow[]>([]);
  const loading = ref(true);
  const switchLoadMap = ref<Record<number, { loading: boolean }>>({});
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const payload: Record<string, unknown> = { ...toRaw(form) };
    Object.assign(payload, tableSort.params());
    await runSearch(() => legalAPI.getDocuments(payload), res => {
      tableSort.accept(res?.sortableFields);
      applyPageResult(pagination, res as any, dataList);
    });
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  function onChange({ row, index }: { row: LegalDocumentRow; index: number }) {
    switchLoadMap.value[index] = { loading: true };
    legalAPI
      .updateDocument({
        id: row.id,
        name: row.name,
        kind: row.kind,
        status: row.status
      })
      .then(() => onSearch())
      .finally(() => {
        switchLoadMap.value[index] = { loading: false };
      });
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    pagination.currentPage = 1;
    onSearch();
  }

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
