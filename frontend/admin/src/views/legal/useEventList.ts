import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { legalAPI } from "@bit-labs.cn/owl-admin-ui/api/legal";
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
    pageSize: 10,
    currentPage: 1,
    background: true
  });

  async function loadOptions() {
    const [docRes, sceneRes] = await Promise.all([legalAPI.getDocumentOptions(), legalAPI.getSceneOptions()]);
    documents.value = Array.isArray(docRes.data) ? docRes.data : [];
    scenes.value = Array.isArray(sceneRes.data) ? sceneRes.data : [];
  }

  async function onSearch() {
    loading.value = true;
    const payload: Record<string, unknown> = { ...toRaw(form) };
    payload.page = pagination.currentPage;
    payload.pageSize = pagination.pageSize;
    try {
      const res = await legalAPI.getEvents(payload);
      dataList.value = res.data?.list ?? [];
      // 分页字段在响应根上（router.PageSuccess），不在 data 里
      pagination.total = res.total ?? 0;
      pagination.pageSize = res.pageSize ?? pagination.pageSize;
      pagination.currentPage = res.currentPage ?? pagination.currentPage;
    } finally {
      loading.value = false;
    }
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    pagination.currentPage = 1;
    onSearch();
  }

  function handleSizeChange(val: number) {
    pagination.pageSize = val;
    pagination.currentPage = 1;
    onSearch();
  }

  function handleCurrentChange(val: number) {
    pagination.currentPage = val;
    onSearch();
  }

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
