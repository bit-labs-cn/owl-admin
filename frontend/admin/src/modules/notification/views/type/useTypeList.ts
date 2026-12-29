import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { onMounted, reactive, ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { typeAPI } from "../../api/notify";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../../../../views/latestRequest";
import type { TypeRow } from "./types";

export function useTypeList() {
  const form = reactive<{ name: string; status?: number }>({ name: "", status: undefined });
  const dataList = ref<TypeRow[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({ total: 0, pageSize: DEFAULT_PAGE_SIZE, currentPage: 1, background: true });

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    await runSearch(
      () =>
        typeAPI.getList({
          ...tableSort.params(),
          name: form.name || undefined,
          status: form.status || undefined
        }),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      }
    );
  }

  function resetForm(formEl?: { resetFields: () => void }) {
    formEl?.resetFields();
    form.status = undefined;
    pagination.currentPage = 1;
    onSearch();
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  onMounted(() => onSearch());

  return { form, dataList, loading, pagination, onSearch, resetForm, tableSort, handleSizeChange, handleCurrentChange };
}
