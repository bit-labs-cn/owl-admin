import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { onMounted, reactive, ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { announcementAPI } from "../../api/notify";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../../../../views/latestRequest";
import type { AnnouncementRow } from "./types";

export function useAnnouncementList() {
  const form = reactive<{ title: string; status?: number }>({ title: "", status: undefined });
  const dataList = ref<AnnouncementRow[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({ total: 0, pageSize: DEFAULT_PAGE_SIZE, currentPage: 1, background: true });

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    await runSearch(
      () =>
        announcementAPI.getList({
          page: pagination.currentPage,
          pageSize: pagination.pageSize,
          title: form.title || undefined,
          status: form.status || undefined
        }),
      res => {
        applyPageResult(pagination, res as any, dataList);
      }
    );
  }

  function resetForm(formEl?: any) {
    formEl?.resetFields();
    form.status = undefined;
    pagination.currentPage = 1;
    onSearch();
  }

  const { handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  onMounted(() => onSearch());

  return { form, dataList, loading, pagination, onSearch, resetForm, handleSizeChange, handleCurrentChange };
}
