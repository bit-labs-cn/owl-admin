import { applyPageResult, useLatestRequest, usePaginationHandlers } from "../latestRequest";
import { type Ref, reactive, ref, onMounted, watch, computed } from "vue";
import type { PaginationProps } from "@pureadmin/table";
import { DEFAULT_PAGE_SIZE, notify, confirmation } from "@bit-labs.cn/owl-ui/ui";
import { roleAPI } from "@bit-labs.cn/owl-admin-ui/api/role";
import { menuApi } from "@bit-labs.cn/owl-admin-ui/api/menu";

import { transformI18n } from "@bit-labs.cn/owl-ui/i18n";
import { getKeyList } from "@pureadmin/utils";

/** 与后端 `router.MenuType` 一致；在拉取菜单后写回节点，避免树节点插槽里反复计算 */
function attachRolePermMenuTypeUi(nodes: unknown[] | undefined) {
  if (!nodes?.length) return;
  for (const raw of nodes) {
    const node = raw as Record<string, unknown>;
    const mt = node.menuType;
    let tagType: "primary" | "success" | "info" | "warning" | "danger" | undefined;
    if (mt === "目录") tagType = "info";
    else if (mt === "菜单") tagType = "primary";
    else if (mt === "按钮") tagType = "success";
    if (tagType) {
      node.rolePermMenuTypeTagType = tagType;
      node.rolePermMenuTypeShowTag = true;
    } else {
      delete node.rolePermMenuTypeTagType;
      node.rolePermMenuTypeShowTag = false;
    }
    attachRolePermMenuTypeUi(node.children as unknown[] | undefined);
  }
}

/** 角色分配树不展示「菜单类型且不在侧边栏显示」的页面（如独立新增/详情页），权限仍通过按钮项分配 */
function filterAssignableMenus(nodes: unknown[] | undefined): unknown[] {
  if (!nodes?.length) return [];

  return nodes
    .filter(raw => {
      const node = raw as { menuType?: string; meta?: { showLink?: boolean } };
      return !(node.menuType === "菜单" && node.meta?.showLink === false);
    })
    .map(raw => {
      const node = raw as Record<string, unknown>;
      return {
        ...node,
        children: filterAssignableMenus(node.children as unknown[] | undefined)
      };
    });
}

export function useRoleList(menuTreeRef: Ref) {
  const form = reactive({ name: "", code: "", status: "" });
  const curRow = ref();
  const dataList = ref([]);
  const treeIds = ref<string[]>([]);
  const treeData = ref<unknown[]>([]);
  const isShow = ref(false);
  const initialMenuIds = ref<Array<string | number>>([]);
  let menuRequest = 0;
  const loading = ref(true);
  const treeSearchValue = ref();
  const switchLoadMap = ref({});
  const isExpandAll = ref(false);
  const isSelectAll = ref(false);
  const permTab = ref<"data" | "menu">("menu");
  const dataScope = ref(0);
  const scopeDeptIds = ref<string[]>([]);

  const treeProps = { value: "id", label: "meta.title", children: "children" };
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

  function onChange({ row, index }) {
    confirmation.confirm(
      `确认要<strong>${row.status === 0 ? "停用" : "启用"}</strong><strong style='color:var(--el-color-primary)'>${row.name}</strong>吗?`,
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
    )
      .then(() => {
        switchLoadMap.value[index] = Object.assign(
          {},
          switchLoadMap.value[index],
          { loading: true }
        );
        setTimeout(() => {
          switchLoadMap.value[index] = Object.assign(
            {},
            switchLoadMap.value[index],
            { loading: false }
          );
          roleAPI.changeStatus(row).then(() => {});
        }, 300);
      })
      .catch(() => {
        row.status === 0 ? (row.status = 1) : (row.status = 0);
      });
  }

  async function handleDelete(row) {
    try {
      await confirmation.confirm(
        `确认删除角色「${row.name}」吗？`,
        "删除角色",
        {
          type: "warning",
          confirmButtonText: "删除",
          confirmButtonClass: "el-button--danger",
          cancelButtonText: "取消",
          closeOnClickModal: false,
          closeOnPressEscape: false
        }
      );
    } catch {
      return;
    }
    roleAPI.deleteRole(row.id).then(() => {
      onSearch();
    });
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, onSearch);

  function handleSelectionChange(val) {
    console.log("handleSelectionChange", val);
  }

  const applied = ref({ ...form });
  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const query = { ...form };
    await runSearch(() => roleAPI.getRoles({
      ...query,
      ...tableSort.params()
    }), res => {
      applied.value = query;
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

  async function handleMenu(row?: any) {
    const { id } = row ?? {};
    const request = ++menuRequest;
    if (id) {
      const menuRes = await roleAPI.getRoleMenuIds(id);
      if (request !== menuRequest) return;
      initialMenuIds.value = menuRes?.data ?? [];
      treeSearchValue.value = "";
      isSelectAll.value = false;
      isExpandAll.value = false;
      curRow.value = row;
      isShow.value = true;
      permTab.value = "menu";
      dataScope.value = Number(row.dataScope) || 0;
      scopeDeptIds.value = (row.scopeDepts ?? [])
        .map((dept: { id?: string | number }) => String(dept.id ?? ""))
        .filter((deptId: string) => deptId && deptId !== "0");

    } else {
      curRow.value = null;
      isShow.value = false;
    }
  }

  function rowStyle({ row: { id } }) {
    return {
      cursor: "pointer",
      background: id === curRow.value?.id ? "var(--el-fill-color-light)" : ""
    };
  }

  async function handleSave() {
    const { id } = curRow.value;
    if (!id) return;
    await roleAPI.assignMenusToRole({
      id,
      menuIds: menuTreeRef.value.getCheckedKeys()
    });
    notify.success("已保存");
  }

  async function handleSaveDataScope() {
    const { id } = curRow.value ?? {};
    if (!id) return;
    if (!dataScope.value) {
      notify.warning("请选择数据权限");
      return;
    }
    await roleAPI.saveDataScope({
      id,
      dataScope: dataScope.value,
      deptIds: dataScope.value === 2 ? scopeDeptIds.value : []
    });
    curRow.value.dataScope = dataScope.value;
    notify.success("已保存");
    onSearch();
  }

  const onQueryChanged = (query: string) => {
    menuTreeRef.value!.filter(query);
  };

  const filterMethod = (query: string, node) => {
    return transformI18n(node.title)!.includes(query);
  };

  onMounted(async () => {
    onSearch();
    const { data: menuData } = await menuApi.getAssignableMenus();
    const assignableMenuData = filterAssignableMenus(menuData);
    attachRolePermMenuTypeUi(assignableMenuData);
    treeIds.value = getKeyList(assignableMenuData, "id");
    treeData.value = assignableMenuData;
  });

  watch(isExpandAll, val => {
    val
      ? menuTreeRef.value?.setExpandedKeys(treeIds.value)
      : menuTreeRef.value?.setExpandedKeys([]);
  });

  watch(isSelectAll, val => {
    val
      ? menuTreeRef.value?.setCheckedKeys(treeIds.value)
      : menuTreeRef.value?.setCheckedKeys([]);
  });

  return {
    applied,
    form,
    isShow,
    initialMenuIds,
    curRow,
    loading,
    rowStyle,
    dataList,
    treeData,
    treeProps,
    pagination,
    isExpandAll,
    isSelectAll,
    permTab,
    dataScope,
    scopeDeptIds,
    treeSearchValue,
    switchLoadMap,
    buttonClass,
    onSearch,
    resetForm,
    onChange,
    handleMenu,
    handleSave,
    handleSaveDataScope,
    handleDelete,
    filterMethod,
    transformI18n,
    onQueryChanged,
    tableSort,
    handleSizeChange,
    handleCurrentChange,
    handleSelectionChange
  };
}
