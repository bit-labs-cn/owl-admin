import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { legalAPI } from "@bit-labs.cn/owl-admin-ui/api/legal";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import type { LegalEventRow, LegalOption } from "./types";

export function useEventList() {
  const form = reactive({
    documentKey: "",
    sceneKey: "",
    action: ""
  });
  const documents = ref<LegalOption[]>([]);
  const scenes = ref<LegalOption[]>([]);
  const dataList = ref<LegalEventRow[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  async function loadOptions() {
    const [docRes, sceneRes] = await Promise.all([legalAPI.getDocumentOptions(), legalAPI.getSceneOptions()]);
    documents.value = Array.isArray(docRes.data) ? docRes.data : [];
    scenes.value = Array.isArray(sceneRes.data) ? sceneRes.data : [];
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const payload: Record<string, unknown> = { ...toRaw(form) };
    payload.page = pagination.currentPage;
    payload.pageSize = pagination.pageSize;
    await runSearch(() => legalAPI.getEvents(payload), res => {
      applyPageResult(pagination, res as any, dataList);
    });
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    pagination.currentPage = 1;
    onSearch();
  }

  const { handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  onMounted(() => {
    loadOptions();
    onSearch();
  });

  return {
    form,
    documents,
    scenes,
    loading,
    dataList,
    pagination,
    onSearch,
    resetForm,
    handleSizeChange,
    handleCurrentChange
  };
}
