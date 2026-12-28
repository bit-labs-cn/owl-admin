import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { SMS_PERMS } from "../../permissions";
import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { smsMessageAPI, type SmsMessageRow } from "../../api/sms/message";
import { pickPageList } from "../../utils/page";

export function useMessageList() {
  const form = reactive({ phone: "", status: "" });
  const dataList = ref<SmsMessageRow[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  async function onSearch() {
    if (!hasPerms(SMS_PERMS.message.list)) return;
    loading.value = true;
    try {
      const payload = toRaw(form);
      const res = await smsMessageAPI.list({
        page: pagination.currentPage,
        pageSize: pagination.pageSize,
        phone: payload.phone || undefined,
        status: payload.status || undefined
      });
      const { list, total } = pickPageList<SmsMessageRow>(res);
      dataList.value = list;
      pagination.total = total;
    } finally {
      loading.value = false;
    }
  }

  function resetForm(formEl?: { resetFields: () => void }) {
    formEl?.resetFields();
    pagination.currentPage = 1;
    return onSearch();
  }

  function handleSizeChange(val: number) {
    pagination.pageSize = val;
    pagination.currentPage = 1;
    return onSearch();
  }

  function handleCurrentChange(val: number) {
    pagination.currentPage = val;
    return onSearch();
  }

  onMounted(() => onSearch());

  return {
    form,
    dataList,
    loading,
    pagination,
    onSearch,
    resetForm,
    handleSizeChange,
    handleCurrentChange
  };
}
