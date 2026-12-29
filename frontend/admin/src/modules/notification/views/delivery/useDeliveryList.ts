import { onMounted, reactive, ref } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { DEFAULT_PAGE_SIZE, message } from "@bit-labs.cn/owl-ui/ui";
import { deliveryAPI } from "../../api/notify";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../../../../views/latestRequest";
import type { DeliveryBatchRow, DeliveryRow } from "./types";

export function useDeliveryList() {
  const form = reactive<{ channel: string; status?: number; recipientType?: number }>({
    channel: "",
    status: undefined,
    recipientType: undefined
  });
  const dataList = ref<DeliveryBatchRow[]>([]);
  const loading = ref(true);
  const detailList = ref<DeliveryRow[]>([]);
  const detailLoading = ref(false);
  const pagination = reactive<PaginationProps>({ total: 0, pageSize: DEFAULT_PAGE_SIZE, currentPage: 1, background: true });

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    await runSearch(
      () =>
        deliveryAPI.getList({
          ...tableSort.params(),
          channel: form.channel || undefined,
          status: form.status ?? undefined,
          recipientType: form.recipientType ?? undefined
        }),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      },
      {
        onError: () => {
          // 接口失败时不能装作「没有记录」，要让人看到是加载失败
          dataList.value = [];
          message("发送记录加载失败，请稍后重试", { type: "error" });
        }
      }
    );
  }

  const runDetail = useLatestRequest(detailLoading);
  async function loadDetail(row: DeliveryBatchRow) {
    detailList.value = [];
    await runDetail(
      () => deliveryAPI.getDetail(row.messageId),
      res => {
        detailList.value = (res?.data ?? []) as DeliveryRow[];
      }
    );
  }

  function resetForm(formEl?: { resetFields: () => void }) {
    formEl?.resetFields();
    form.channel = "";
    form.status = undefined;
    form.recipientType = undefined;
    pagination.currentPage = 1;
    onSearch();
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  onMounted(() => onSearch());

  return {
    form,
    dataList,
    loading,
    detailList,
    detailLoading,
    pagination,
    onSearch,
    loadDetail,
    resetForm,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
