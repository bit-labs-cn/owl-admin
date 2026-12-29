import { reactive, ref, computed, onMounted } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { DEFAULT_PAGE_SIZE, confirmation } from "@bit-labs.cn/owl-ui/ui";
import { userGroupAPI } from "@bit-labs.cn/owl-admin-ui/api/user-group";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";

export function useUserGroupList() {
  const form = reactive({ name: "", code: "", status: "" });
  const dataList = ref([]);
  const loading = ref(true);
  const switchLoadMap = ref({});
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  const buttonClass = computed(() => [
    "!h-[20px]",
    "reset-margin",
    "!text-gray-500",
    "dark:!text-white",
    "dark:hover:!text-primary"
  ]);

  function onBeforeStatusChange({ row, index }): Promise<boolean> {
    const actionText = row.status === 1 ? "停用" : "启用";
    const newStatus = row.status === 1 ? 2 : 1;
    return confirmation.confirm(
      `确认要<strong>${actionText}</strong><strong style='color:var(--el-color-primary)'>${row.name}</strong>吗?`,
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
    ).then(() => {
      switchLoadMap.value[index] = Object.assign(
        {},
        switchLoadMap.value[index],
        { loading: true }
      );
      userGroupAPI
        .changeStatus({ ...row, status: newStatus })
        .finally(() => {
          switchLoadMap.value[index] = Object.assign(
            {},
            switchLoadMap.value[index],
            { loading: false }
          );
        });
      return true;
    });
  }

  function handleDelete(row) {
    userGroupAPI.remove(row.id).then(() => {
      onSearch();
    });
  }

  const applied = ref({ ...form });
  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const query = { ...form };
    await runSearch(
      () => userGroupAPI.getList({
        ...query,
        ...tableSort.params()
      }),
      res => {
        applied.value = query;
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      }
    );
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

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
    applied,
    form,
    loading,
    dataList,
    pagination,
    switchLoadMap,
    buttonClass,
    onSearch,
    resetForm,
    onBeforeStatusChange,
    handleDelete,
    tableSort,
    handleSizeChange,
    handleCurrentChange
  };
}
