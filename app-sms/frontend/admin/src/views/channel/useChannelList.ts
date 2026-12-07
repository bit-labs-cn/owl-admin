import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { smsChannelAPI, type SmsChannelRow } from "../../api/sms/channel";
import { pickPageList } from "../../utils/page";

export function useChannelList() {
  const form = reactive({ name: "" });
  const dataList = ref<SmsChannelRow[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: 10,
    currentPage: 1,
    background: true
  });

  async function onSearch() {
    loading.value = true;
    try {
      const payload = toRaw(form);
      const res = await smsChannelAPI.list({
        page: pagination.currentPage,
        pageSize: pagination.pageSize,
        name: payload.name || undefined
      });
      const { list, total } = pickPageList<SmsChannelRow>(res);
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
