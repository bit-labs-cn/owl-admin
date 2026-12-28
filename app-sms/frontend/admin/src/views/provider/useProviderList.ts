import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { SMS_PERMS } from "../../permissions";
import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { smsProviderAPI, type SmsProviderRow } from "../../api/sms/provider";
import { pickPageList } from "../../utils/page";

export function useProviderList() {
  const form = reactive({ name: "", code: "" });
  const dataList = ref<SmsProviderRow[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  async function onSearch() {
    if (!hasPerms(SMS_PERMS.provider.list)) return;
    loading.value = true;
    try {
      const payload = toRaw(form);
      const res = await smsProviderAPI.list({
        page: pagination.currentPage,
        pageSize: pagination.pageSize,
        name: payload.name || undefined,
        code: payload.code || undefined
      });
      const { list, total } = pickPageList<SmsProviderRow>(res);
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
