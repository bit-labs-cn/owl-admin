import { reactive, ref, onMounted } from "vue";
import { deptAPI } from "@bit-labs.cn/owl-admin-ui/api/dept";
import { isAllEmpty } from "@pureadmin/utils";
import { handleTree } from "@bit-labs.cn/owl-ui/core";
import { useLatestRequest } from "../latestRequest";
import { DepartmentStatus } from "./types";

export function useDeptList() {
  const form = reactive({ name: "", status: null });
  const dataList = ref([]);
  const loading = ref(true);

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    await runSearch(() => deptAPI.getDepts(), ({ data }) => {
      let newData = data;
      if (!isAllEmpty(form.name)) {
        newData = newData.filter(item => item.name.includes(form.name));
      }
      if (!isAllEmpty(form.status)) {
        newData = newData.filter(item => item.status === form.status);
      }
      dataList.value = handleTree(newData);
    });
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    onSearch();
  }

  function formatHigherDeptOptions(treeList) {
    if (!treeList || !treeList.length) return;
    const newTreeList = [];
    for (let i = 0; i < treeList.length; i++) {
      treeList[i].disabled = treeList[i].status === DepartmentStatus.Disabled;
      formatHigherDeptOptions(treeList[i].children);
      newTreeList.push(treeList[i]);
    }
    return newTreeList;
  }

  function handleSelectionChange(val) {
    console.log("handleSelectionChange", val);
  }

  onMounted(() => {
    onSearch();
  });

  return {
    form,
    loading,
    dataList,
    onSearch,
    resetForm,
    formatHigherDeptOptions,
    handleSelectionChange
  };
}
