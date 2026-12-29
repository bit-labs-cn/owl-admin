import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { onMounted, reactive, ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { templateAPI, typeAPI } from "../../api/notify";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../../../../views/latestRequest";
import type { TemplateRow, TypeOption } from "./types";

export function useTemplateList() {
  const form = reactive<{ typeCode: string }>({ typeCode: "" });
  const dataList = ref<TemplateRow[]>([]);
  const typeOptions = ref<TypeOption[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({ total: 0, pageSize: DEFAULT_PAGE_SIZE, currentPage: 1, background: true });

  async function loadTypes() {
    const res = await typeAPI.options();
    typeOptions.value = (res?.data ?? []) as TypeOption[];
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    await runSearch(
      () =>
        templateAPI.getList({
          ...tableSort.params(),
          typeCode: form.typeCode || undefined
        }),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      }
    );
  }

  function resetForm(formEl?: { resetFields: () => void }) {
    formEl?.resetFields();
    form.typeCode = "";
    pagination.currentPage = 1;
    onSearch();
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  onMounted(() => {
    loadTypes();
    onSearch();
  });

  return {
    form,
    dataList,
    typeOptions,
    loading,
    pagination,
    onSearch,
    resetForm,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
