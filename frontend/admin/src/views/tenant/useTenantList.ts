import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import { reactive, ref, toRaw, onMounted } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { DEFAULT_PAGE_SIZE, confirmation } from "@bit-labs.cn/owl-ui/ui";
import { tenantAPI, type TenantItem } from "@bit-labs.cn/owl-admin-ui/api/tenant";
import { useUserStoreHook } from "@bit-labs.cn/owl-ui/core";

export function useTenantList() {
  const form = reactive<{
    code: string;
    name: string;
    status: "" | number;
  }>({
    code: "",
    name: "",
    status: ""
  });

  const dataList = ref<TenantItem[]>([]);
  const loading = ref(true);
  const switchLoadMap = ref<Record<number, { loading: boolean }>>({});
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  async function onBeforeStatusChange({
    row,
    index
  }: {
    row: TenantItem;
    index: number;
  }): Promise<boolean> {
    if (row.isPlatform) {
      return false;
    }
    const actionText = row.status === 1 ? "停用" : "启用";
    const newStatus = row.status === 1 ? 2 : 1;
    await confirmation.confirm(
      `确认要<strong>${actionText}</strong>租户 <strong style='color:var(--el-color-primary)'>${row.name}</strong> 吗?`,
      "系统提示",
      {
        confirmButtonText: "确定",
        cancelButtonText: "取消",
        type: "warning",
        dangerouslyUseHTMLString: true,
        draggable: true,
        closeOnClickModal: false,
        closeOnPressEscape: false
      }
    );

    switchLoadMap.value[index] = { ...switchLoadMap.value[index], loading: true };
    try {
      await tenantAPI.changeStatus(row.code, newStatus);
      void useUserStoreHook().fetchMyTenants();
      return true;
    } finally {
      switchLoadMap.value[index] = { ...switchLoadMap.value[index], loading: false };
    }
  }

  function handleDelete(row: TenantItem) {
    if (row.isPlatform) return;
    tenantAPI.deleteTenant(row.code).then(() => {
      if (dataList.value.length === 1 && pagination.currentPage > 1) {
        pagination.currentPage -= 1;
      }
      onSearch();
      void useUserStoreHook().fetchMyTenants();
    });
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const raw = toRaw(form);
    const params: Record<string, any> = {
      ...tableSort.params()
    };
    if (raw.code?.trim()) params.code = raw.code.trim();
    if (raw.name?.trim()) params.name = raw.name.trim();
    if (raw.status !== "" && raw.status !== undefined && raw.status !== null) {
      params.status = raw.status;
    }
    await runSearch(() => tenantAPI.getTenants(params), res => {
      tableSort.accept(res?.sortableFields);
      applyPageResult(pagination, res as any, dataList);
    });
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    pagination.currentPage = 1;
    onSearch();
  }

  onMounted(() => {
    onSearch();
  });

  return {
    form,
    loading,
    dataList,
    pagination,
    switchLoadMap,
    onSearch,
    resetForm,
    onBeforeStatusChange,
    handleDelete,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
