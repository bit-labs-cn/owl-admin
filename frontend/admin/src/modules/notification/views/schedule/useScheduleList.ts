import { onMounted, reactive, ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { DEFAULT_PAGE_SIZE, message } from "@bit-labs.cn/owl-ui/ui";
import { scheduleAPI } from "../../api/notify";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../../../../views/latestRequest";
import type { ScheduleRow } from "./types";

export function useScheduleList() {
  const form = reactive<{ keyword: string; status?: number }>({
    keyword: "",
    status: undefined
  });
  const dataList = ref<ScheduleRow[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({ total: 0, pageSize: DEFAULT_PAGE_SIZE, currentPage: 1, background: true });

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    await runSearch(
      () =>
        scheduleAPI.getList({
          ...tableSort.params(),
          keyword: form.keyword || undefined,
          status: form.status ?? undefined
        }),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      },
      {
        onError: () => {
          // 接口失败时不能装作「没有任务」，要让人看到是加载失败
          dataList.value = [];
          message("定时发送列表加载失败，请稍后重试", { type: "error" });
        }
      }
    );
  }

  function resetForm(formEl?: { resetFields: () => void }) {
    formEl?.resetFields();
    form.keyword = "";
    form.status = undefined;
    pagination.currentPage = 1;
    onSearch();
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  onMounted(() => onSearch());

  return {
    form,
    dataList,
    loading,
    pagination,
    onSearch,
    resetForm,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
