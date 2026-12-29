import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { legalAPI } from "@bit-labs.cn/owl-admin-ui/api/legal";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import type { LegalSceneRow } from "./types";

export function useSceneList() {
  const form = reactive({
    name: "",
    kind: ""
  });
  const dataList = ref<LegalSceneRow[]>([]);
  const loading = ref(true);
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
    await runSearch(() => legalAPI.getScenes(payload), res => {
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

  return { form, loading, dataList, pagination, onSearch, resetForm, tableSort, handleSizeChange, handleCurrentChange };
}
