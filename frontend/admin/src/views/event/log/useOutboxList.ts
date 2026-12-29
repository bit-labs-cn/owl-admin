import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import {
  onActivated,
  onDeactivated,
  onMounted,
  onUnmounted,
  reactive,
  ref,
  toRaw
} from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { getOutboxList } from "@bit-labs.cn/owl-admin-ui/api/event";
import {
  applyPageResult,
  useLatestRequest,
  usePaginationHandlers
} from "../../latestRequest";
import type { EventOutboxRow } from "../types";

const AUTO_REFRESH_INTERVAL = 5000;

export function useOutboxList(initialStatus?: string | number) {
  const form = reactive({
    eventId: "",
    eventType: "",
    source: "",
    subject: "",
    // 工作台 KPI 会把状态放在 query 里传进来，转成数字才能和下拉选项对上
    status: (initialStatus === "" || initialStatus == null
      ? ""
      : Number(initialStatus)) as number | string,
    createdAt: [] as string[]
  });

  const dataList = ref<EventOutboxRow[]>([]);
  const loading = ref(true);
  const autoRefresh = ref(false);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  let timer: ReturnType<typeof setInterval> | null = null;

  function buildParams() {
    const raw = toRaw(form);
    const params: Record<string, unknown> = {
      ...tableSort.params()
    };
    if (raw.eventId) params.eventId = raw.eventId.trim();
    if (raw.eventType) params.eventType = raw.eventType.trim();
    if (raw.source) params.source = raw.source.trim();
    if (raw.subject) params.subject = raw.subject.trim();
    if (raw.status !== "" && raw.status != null)
      params.status = Number(raw.status);
    if (raw.createdAt && raw.createdAt.length === 2) {
      const start = Math.floor(new Date(raw.createdAt[0]).getTime() / 1000);
      const end = Math.floor(new Date(raw.createdAt[1]).getTime() / 1000);
      params.createdAt = `${start},${end}`;
    }
    return params;
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch(silent = false) {
    await runSearch(
      () => getOutboxList(buildParams()),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      },
      { silentLoading: silent }
    );
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    form.eventId = "";
    form.eventType = "";
    form.source = "";
    form.subject = "";
    form.status = "";
    form.createdAt = [];
    pagination.currentPage = 1;
    onSearch();
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(
    pagination,
    onSearch
  );

  function stopTimer() {
    if (timer) {
      clearInterval(timer);
      timer = null;
    }
  }

  function toggleAutoRefresh(value: boolean) {
    autoRefresh.value = value;
    stopTimer();
    if (value) timer = setInterval(() => onSearch(true), AUTO_REFRESH_INTERVAL);
  }

  onMounted(() => onSearch());
  onActivated(() => {
    if (autoRefresh.value && !timer) {
      timer = setInterval(() => onSearch(true), AUTO_REFRESH_INTERVAL);
    }
  });
  // 页面被 keep-alive 缓存时停掉定时器，避免在后台持续请求
  onDeactivated(stopTimer);
  onUnmounted(stopTimer);

  return {
    form,
    loading,
    dataList,
    pagination,
    autoRefresh,
    onSearch,
    resetForm,
    tableSort,
    handleSizeChange,
    handleCurrentChange,
    toggleAutoRefresh
  };
}
