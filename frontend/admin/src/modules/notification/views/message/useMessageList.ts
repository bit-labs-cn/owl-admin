import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { onMounted, reactive, ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { messageAPI, typeAPI } from "../../api/notify";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../../../../views/latestRequest";
import type { MessageDetail, MessageRow } from "./types";

export function useMessageList() {
  const form = reactive<{ title: string; typeCode: string }>({
    title: "",
    typeCode: ""
  });
  const typeOptions = ref<{ code: string; name: string }[]>([]);
  const dataList = ref<MessageRow[]>([]);
  const loading = ref(true);
  const detail = ref<MessageDetail>();
  const pagination = reactive<PaginationProps>({ total: 0, pageSize: DEFAULT_PAGE_SIZE, currentPage: 1, background: true });

  async function loadTypes() {
    try {
      const res = await typeAPI.options();
      typeOptions.value = (res?.data ?? []) as { code: string; name: string }[];
    } catch {
      typeOptions.value = [];
    }
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    await runSearch(
      () =>
        messageAPI.getList({
          ...tableSort.params(),
          title: form.title || undefined,
          typeCode: form.typeCode || undefined
        }),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      }
    );
  }

  async function loadDetail(row: MessageRow) {
    detail.value = undefined;
    const res = await messageAPI.detail(row.id);
    detail.value = (res?.data ?? undefined) as MessageDetail | undefined;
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
    typeOptions,
    dataList,
    loading,
    detail,
    pagination,
    onSearch,
    loadDetail,
    resetForm,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
