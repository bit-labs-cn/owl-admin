import { reactive, ref, onMounted } from "vue";
import { menuApi } from "@bit-labs.cn/owl-admin-ui/api/menu";
import { transformI18n } from "@bit-labs.cn/owl-ui/plugins/i18n";
import { isAllEmpty } from "@pureadmin/utils";
import { useLatestRequest } from "../latestRequest";

export function useMenuList() {
  const form = reactive({ title: "" });
  const dataList = ref([]);
  const loading = ref(true);

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    onSearch();
  }

  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    await runSearch(() => menuApi.getMenus(), ({ data }) => {
      let newData = data;
      if (!isAllEmpty(form.title)) {
        newData = newData.filter(item =>
          transformI18n(item.title).includes(form.title)
        );
      }
      dataList.value = newData;
    });
  }

  function formatHigherMenuOptions(treeList) {
    if (!treeList || !treeList.length) return;
    const newTreeList = [];
    for (let i = 0; i < treeList.length; i++) {
      treeList[i].title = transformI18n(treeList[i].title);
      formatHigherMenuOptions(treeList[i].children);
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
    formatHigherMenuOptions,
    handleSelectionChange
  };
}
