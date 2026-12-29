import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted, toRaw, watch } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { legalAPI } from "@bit-labs.cn/owl-admin-ui/api/legal";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import type { LegalOption, LegalVersionRow } from "./types";

export function useVersionList() {
  const documents = ref<LegalOption[]>([]);
  const form = reactive({
    documentId: ""
  });
  const dataList = ref<LegalVersionRow[]>([]);
  const loading = ref(false);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  async function loadDocuments() {
    const { data } = await legalAPI.getDocumentOptions();
    documents.value = Array.isArray(data) ? data : [];
    if (!form.documentId && documents.value[0]?.id) {
      form.documentId = documents.value[0].id;
    }
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    if (!form.documentId) {
      tableSort.accept();
      dataList.value = [];
      pagination.total = 0;
      return;
    }
    const payload: Record<string, unknown> = { ...toRaw(form) };
    Object.assign(payload, tableSort.params());
    await runSearch(() => legalAPI.getVersions(payload), res => {
      tableSort.accept(res?.sortableFields);
      applyPageResult(pagination, res as any, dataList);
    });
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  watch(
    () => form.documentId,
    () => {
      pagination.currentPage = 1;
      onSearch();
    }
  );

  onMounted(async () => {
    await loadDocuments();
  });

  return {
    documents,
    form,
    loading,
    dataList,
    pagination,
    loadDocuments,
    onSearch,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
