import { hasPerms } from "@bit-labs.cn/owl-ui/core";
import { SMS_PERMS } from "../../permissions";
import { DEFAULT_PAGE_SIZE } from "@bit-labs.cn/owl-ui/ui";
import { reactive, ref, onMounted, toRaw } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { smsTemplateAPI, type SmsTemplateRow } from "../../api/sms/template";
import { pickPageList } from "../../utils/page";

export function useTemplateList() {
  const form = reactive({ name: "", code: "", status: "" });
  const dataList = ref<SmsTemplateRow[]>([]);
  const loading = ref(true);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  async function onSearch() {
    if (!hasPerms(SMS_PERMS.template.list)) return;
    loading.value = true;
    try {
      const payload = toRaw(form);
      const res = await smsTemplateAPI.list({
        page: pagination.currentPage,
        pageSize: pagination.pageSize,
        name: payload.name || undefined,
        code: payload.code || undefined,
        status: payload.status || undefined
      });
      const { list, total } = pickPageList<SmsTemplateRow>(res);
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
