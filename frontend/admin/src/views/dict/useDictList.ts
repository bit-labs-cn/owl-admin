import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { onMounted, reactive, ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { isAllEmpty } from "@pureadmin/utils";
import {
  dictAPI,
  type DictItemRow,
  type DictRow
} from "@bit-labs.cn/owl-admin-ui/api/dict";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import type { DictQueryForm } from "./types";

export function useDictList() {
  const form = reactive<DictQueryForm>({
    name: "",
    type: "",
    status: ""
  });

  const dataList = ref<DictRow[]>([]);
  const itemList = ref<DictItemRow[]>([]);
  const curDict = ref<DictRow | null>(null);
  const loading = ref(true);
  const itemLoading = ref(false);

  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  const runItemLoad = useLatestRequest(itemLoading);
  async function loadDictItems(dictID: string) {
    await runItemLoad(
      () => dictAPI.getDictItems(dictID),
      res => {
        if (curDict.value?.id !== dictID) return;
        itemList.value = Array.isArray(res?.data) ? res.data : [];
      }
    );
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const params: Record<string, unknown> = {
      ...tableSort.params()
    };
    if (!isAllEmpty(form.name)) params.name = form.name.trim();
    if (!isAllEmpty(form.type)) params.type = form.type.trim();
    if (!isAllEmpty(form.status)) params.status = form.status;

    await runSearch(
      () => dictAPI.getDicts(params),
      async res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList as any);
        const list = dataList.value;
        if (list.length === 0) {
          curDict.value = null;
          itemList.value = [];
          return;
        }
        const matched = curDict.value
          ? list.find(item => item.id === curDict.value?.id)
          : undefined;
        const target = matched ?? list[0];
        curDict.value = target;
        await loadDictItems(target.id);
      }
    );
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  function resetForm(formEl: any) {
    if (!formEl) return;
    formEl.resetFields();
    pagination.currentPage = 1;
    onSearch();
  }

  function selectDict(row: DictRow) {
    if (!row?.id || curDict.value?.id === row.id) return;
    curDict.value = row;
    void loadDictItems(row.id);
  }

  function refreshItems() {
    if (!curDict.value?.id) return;
    void loadDictItems(curDict.value.id);
  }

  function rowStyle({ row }: { row: DictRow }) {
    return {
      cursor: "pointer",
      background:
        row.id === curDict.value?.id ? "var(--el-color-primary-light-9)" : ""
    };
  }

  onMounted(() => {
    void onSearch();
  });

  return {
    form,
    dataList,
    itemList,
    curDict,
    loading,
    itemLoading,
    pagination,
    onSearch,
    resetForm,
    selectDict,
    refreshItems,
    rowStyle,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
