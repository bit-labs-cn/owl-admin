import { reactive, ref, onMounted } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { isAllEmpty } from "@pureadmin/utils";
import { DEFAULT_PAGE_SIZE, message } from "@bit-labs.cn/owl-ui/ui";
import {
  tenantManagerAPI,
  type TenantManagerGrantView,
  type TenantManagerOptionTenant
} from "@bit-labs.cn/owl-admin-ui/api/tenant";
import {
  applyPageResult,
  useLatestRequest,
  usePaginationHandlers
} from "../../latestRequest";

export function useTenantManagerList() {
  const form = reactive({
    username: "",
    tenantCode: "",
    status: "" as string | number
  });

  const dataList = ref<TenantManagerGrantView[]>([]);
  const tenantOptions = ref<TenantManagerOptionTenant[]>([]);
  const loading = ref(true);
  const switchLoadMap = ref<Record<string, boolean>>({});
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  async function loadOptions() {
    const res = await tenantManagerAPI.getOptions();
    tenantOptions.value = res?.data?.tenants ?? [];
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    form.username = "";
    form.tenantCode = "";
    form.status = "";
    pagination.currentPage = 1;
    void onSearch();
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const params: Record<string, any> = {
      ...tableSort.params()
    };
    if (!isAllEmpty(form.username)) params.username = form.username;
    if (!isAllEmpty(form.tenantCode)) params.tenantCode = form.tenantCode;
    if (!isAllEmpty(form.status)) params.status = Number(form.status);

    await runSearch(
      () => tenantManagerAPI.getManagers(params),
      res => {
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      }
    );
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(
    pagination,
    onSearch
  );

  function onBeforeStatusChange(row: TenantManagerGrantView) {
    return () => {
      const nextStatus = row.status === 1 ? 2 : 1;
      switchLoadMap.value[row.userId] = true;
      return tenantManagerAPI
        .changeStatus(row.userId, nextStatus)
        .then(res => {
          if (res.success) {
            message(
              `已${nextStatus === 1 ? "启用" : "停用"}【${row.username}】的跨组织管理权限`,
              { type: "success" }
            );
            return true;
          }
          message(res.msg || "状态修改失败", { type: "error" });
          return false;
        })
        .catch(() => false)
        .finally(() => {
          switchLoadMap.value[row.userId] = false;
          void onSearch();
        });
    };
  }

  async function handleDelete(row: TenantManagerGrantView) {
    const res = await tenantManagerAPI.deleteManager(row.userId);
    if (res.success) {
      message(`已撤销【${row.username}】的组织管理授权`, { type: "success" });
      await onSearch();
    }
  }

  onMounted(() => {
    void loadOptions();
    void onSearch();
  });

  return {
    form,
    loading,
    dataList,
    tenantOptions,
    pagination,
    switchLoadMap,
    onSearch,
    loadOptions,
    resetForm,
    onBeforeStatusChange,
    handleDelete,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
