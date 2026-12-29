import {
  applyPageResult,
  useLatestRequest,
  usePaginationHandlers
} from "../latestRequest";
import "./reset.css";
import {
  type Ref,
  h,
  ref,
  watch,
  reactive,
  computed,
  onMounted
} from "vue";
import type { PaginationProps } from "@pureadmin/table";
import type {
  UserFormData,
  RoleFormItemProps,
  UserSourceOption
} from "./types";
import { ElForm, ElInput, ElFormItem, ElProgress } from "element-plus";
import {
  DEFAULT_PAGE_SIZE,
  confirmation,
  message,
  defaultAvatar,
  useDialog
} from "@bit-labs.cn/owl-ui/ui";
import { handleTree } from "@bit-labs.cn/owl-ui/core";
import { getKeyList, isAllEmpty, deviceDetection } from "@pureadmin/utils";
import { zxcvbn } from "@zxcvbn-ts/core";
import { deptAPI } from "@bit-labs.cn/owl-admin-ui/api/dept";
import { userManageAPI as userAPI } from "@bit-labs.cn/owl-admin-ui/api/user";
import { roleAPI } from "@bit-labs.cn/owl-admin-ui/api/role";
import UserForm from "./UserForm.vue";
import UserRoleForm from "./UserRoleForm.vue";
import UserImportForm from "./UserImportForm.vue";
import UserIdentityList from "./UserIdentityList.vue";
import BatchRoleForm from "./BatchRoleForm.vue";
import BatchDeptForm from "./BatchDeptForm.vue";

import { resolveComponent } from "vue";

export function useUserList(tableRef: Ref, treeRef: Ref) {
  const dialogService = useDialog();
  const ReCropperPreview = resolveComponent("ReCropperPreview");
  const form = reactive({
    deptId: "",
    username: "",
    phone: "",
    status: "",
    source: ""
  });
  const sourceOptions = ref<UserSourceOption[]>([]);
  const sourceLabelMap = computed(() => {
    const map: Record<string, string> = {};
    for (const opt of sourceOptions.value) {
      map[opt.stored ?? ""] = opt.label;
    }
    return map;
  });
  const formRef = ref();
  const ruleFormRef = ref();
  const dataList = ref([]);
  const loading = ref(true);
  const avatarInfo = ref();
  const switchLoadMap = ref({});
  const higherDeptOptions = ref();
  const treeData = ref([]);
  const treeLoading = ref(true);
  const selectedNum = ref(0);
  const pagination = reactive<PaginationProps>({
    total: 0,
    pageSize: DEFAULT_PAGE_SIZE,
    currentPage: 1,
    background: true
  });

  const pwdForm = reactive({ newPwd: "" });
  const pwdProgress = [
    { color: "#e74242", text: "非常弱" },
    { color: "#EFBD47", text: "弱" },
    { color: "#ffa500", text: "一般" },
    { color: "#1bbf1b", text: "强" },
    { color: "#008000", text: "非常强" }
  ];
  const curScore = ref();
  const roleOptions = ref([]);

  function onChange({ row, index }) {
    confirmation
      .confirm(
        `确认要<strong>${row.status === 2 ? "停用" : "启用"}</strong><strong style='color:var(--el-color-primary)'>${row.username}</strong>用户吗?`,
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
          userAPI.changeStatus(row.id, row.status).then(() => {
            onSearch();
          });
        }, 300);
      })
      .catch(() => {
        row.status === 2 ? (row.status = 1) : (row.status = 2);
      });
  }

  async function handleDelete(row) {
    try {
      await confirmation.confirm(
        `确认删除用户「${row.nickname || row.username}」吗？`,
        "删除用户",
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
    userAPI.deleteUser(row.id).then(() => {
      onSearch();
    });
  }

  const { tableSort, handleSizeChange, handleCurrentChange } = usePaginationHandlers(
    pagination,
    onSearch
  );

  function handleSelectionChange(val) {
    selectedNum.value = val.length;
    tableRef.value.setAdaptive();
  }

  function onSelectionCancel() {
    selectedNum.value = 0;
    tableRef.value.getTableRef().clearSelection();
  }

  function getSelectedUsers() {
    return tableRef.value?.getTableRef()?.getSelectionRows?.() ?? [];
  }

  function getSelectedIds() {
    return getKeyList(getSelectedUsers(), "id") as Array<string | number>;
  }

  function clearSelectionAndRefresh() {
    tableRef.value.getTableRef().clearSelection();
    selectedNum.value = 0;
    onSearch();
  }

  async function onbatchDel() {
    const ids = getSelectedIds();
    if (!ids.length) {
      message("请先勾选用户", { type: "warning" });
      return;
    }
    try {
      await confirmation.confirm(
        `确认删除选中的 ${ids.length} 个用户吗？删除后不可恢复。`,
        "批量删除",
        {
          confirmButtonText: "删除",
          cancelButtonText: "取消",
          type: "warning",
          draggable: true,
          closeOnClickModal: false,
          closeOnPressEscape: false
        }
      );
    } catch {
      return;
    }
    await userAPI.batchDeleteUsers(ids);
    clearSelectionAndRefresh();
  }

  async function onBatchChangeStatus(status: 1 | 2) {
    const ids = getSelectedIds();
    if (!ids.length) {
      message("请先勾选用户", { type: "warning" });
      return;
    }
    const action = status === 1 ? "启用" : "停用";
    try {
      await confirmation.confirm(
        `确认${action}选中的 ${ids.length} 个用户吗？`,
        `批量${action}`,
        {
          confirmButtonText: "确定",
          cancelButtonText: "取消",
          type: "warning",
          draggable: true,
          closeOnClickModal: false,
          closeOnPressEscape: false
        }
      );
    } catch {
      return;
    }
    await userAPI.batchChangeStatus(ids, status);
    clearSelectionAndRefresh();
  }

  function openBatchRoleDialog() {
    const ids = getSelectedIds();
    if (!ids.length) {
      message("请先勾选用户", { type: "warning" });
      return;
    }
    const formRefLocal = ref();
    dialogService.open({
      title: "批量修改角色",
      width: "480px",
      draggable: true,
      alignCenter: true,
      closeOnClickModal: false,
      fullscreen: deviceDetection(),
      props: {
        formInline: {
          selectedCount: ids.length,
          roleOptions: roleOptions.value ?? [],
          ids: []
        }
      },
      contentRenderer: ({ options }) =>
        h(BatchRoleForm, {
          ref: formRefLocal,
          formInline: options.props.formInline
        }),
      beforeSure: done => {
        const curData = formRefLocal.value.getFormData();
        return userAPI.batchAssignRoles(ids, curData.ids ?? []).then(() => {
          done();
          clearSelectionAndRefresh();
        });
      }
    });
  }

  function openBatchDeptDialog() {
    const ids = getSelectedIds();
    if (!ids.length) {
      message("请先勾选用户", { type: "warning" });
      return;
    }
    const formRefLocal = ref();
    dialogService.open({
      title: "批量修改部门",
      width: "480px",
      draggable: true,
      alignCenter: true,
      closeOnClickModal: false,
      fullscreen: deviceDetection(),
      props: {
        formInline: {
          selectedCount: ids.length,
          higherDeptOptions: formatHigherDeptOptions(higherDeptOptions.value),
          parentId: ""
        }
      },
      contentRenderer: ({ options }) =>
        h(BatchDeptForm, {
          ref: formRefLocal,
          formInline: options.props.formInline
        }),
      beforeSure: done => {
        const curData = formRefLocal.value.getFormData();
        return userAPI.batchAssignDept(ids, curData.parentId ?? "").then(() => {
          done();
          clearSelectionAndRefresh();
        });
      }
    });
  }

  const department = ref("");
  const appliedDepartment = ref("");
  const applied = ref({ ...form });
  const runSearch = useLatestRequest(loading);
  async function onSearch() {
    const query = { ...form };
    const selectedDepartment = department.value;
    const params: Record<string, unknown> = {
      ...query,
      ...tableSort.params()
    };
    if (!params.source) delete params.source;
    await runSearch(
      () => userAPI.getUserList(params),
      res => {
        appliedDepartment.value = selectedDepartment;
        applied.value = query;
        tableSort.accept(res?.sortableFields);
        applyPageResult(pagination, res as any, dataList);
      }
    );
  }

  function resetForm(formEl) {
    if (!formEl) return;
    formEl.resetFields();
    department.value = "";
    form.deptId = "";
    pagination.currentPage = 1;
    treeRef.value.onTreeReset();
    onSearch();
  }

  function onTreeSelect({ id, name, selected }) {
    department.value = selected ? name : "";
    form.deptId = selected ? id : "";
    pagination.currentPage = 1;
    onSearch();
  }

  function formatHigherDeptOptions(treeList) {
    if (!treeList || !treeList.length) return;
    const newTreeList = [];
    for (let i = 0; i < treeList.length; i++) {
      treeList[i].disabled = treeList[i].status === 0;
      formatHigherDeptOptions(treeList[i].children);
      newTreeList.push(treeList[i]);
    }
    return newTreeList;
  }

  function openDialog(title = "新增", row?: UserFormData) {
    dialogService.open({
      title: `${title}用户`,
      props: {
        formInline: {
          title,
          higherDeptOptions: formatHigherDeptOptions(higherDeptOptions.value),
          id: row?.id ?? "",
          nickname: row?.nickname ?? "",
          username: row?.username ?? "",
          password: row?.password ?? "",
          phone: row?.phone ?? "",
          email: row?.email ?? "",
          sex: row?.sex ?? 0,
          status: row?.status ?? 1,
          avatar: row?.avatar ?? "",
          remark: row?.remark ?? "",
          parentId: (row as any)?.depts?.[0]?.id ?? "",
          openCropDialog
        }
      },
      width: "min(760px, 94vw)",
      draggable: true,
      fullscreen: deviceDetection(),
      fullscreenIcon: true,
      closeOnClickModal: false,
      contentRenderer: () => h(UserForm, { ref: formRef, formInline: null }),
      beforeSure: async (done, { options }) => {
        const valid = await formRef.value.getRef().validate().catch(() => false);
        if (!valid) return;
        const data = options.props.formInline as UserFormData;
        if (title === "新增") {
          await userAPI.createUser(data);
        } else {
          await userAPI.updateUser(data);
          if (data.avatar && data.id) {
            await userAPI.changeAvatar(String(data.id), data.avatar);
          }
        }
        done();
        await onSearch();
      }
    });
  }

  const cropRef = ref();
  /** 打开裁剪头像弹窗，用于修改用户表单内更换头像 */
  function openCropDialog(
    initialAvatar: string,
    onDone: (url: string) => void
  ) {
    dialogService.open({
      title: "裁剪、上传头像",
      width: "40%",
      closeOnClickModal: false,
      fullscreen: deviceDetection(),
      contentRenderer: () =>
        h(ReCropperPreview, {
          ref: cropRef,
          imgSrc: initialAvatar || defaultAvatar(),
          onCropper: ({ base64 }: { base64: string }) =>
            (avatarInfo.value = base64)
        }),
      beforeSure: done => {
        if (avatarInfo.value) onDone(avatarInfo.value);
        done();
      },
      closeCallBack: () => cropRef.value?.hidePopover?.()
    });
  }

  watch(
    pwdForm,
    ({ newPwd }) =>
      (curScore.value = isAllEmpty(newPwd) ? -1 : zxcvbn(newPwd).score)
  );

  function handleReset(row) {
    dialogService.open({
      title: `重置 ${row.username} 用户的密码`,
      width: "30%",
      draggable: true,
      closeOnClickModal: false,
      fullscreen: deviceDetection(),
      contentRenderer: () => (
        <>
          <ElForm ref={ruleFormRef} model={pwdForm}>
            <ElFormItem
              prop="newPwd"
              rules={[
                { required: true, message: "请输入新密码", trigger: "blur" }
              ]}
            >
              <ElInput
                clearable
                show-password
                type="password"
                v-model={pwdForm.newPwd}
                placeholder="请输入新密码"
              />
            </ElFormItem>
          </ElForm>
          <div class="mt-4 flex">
            {pwdProgress.map(({ color, text }, idx) => (
              <div
                class="w-[19vw]"
                style={{ marginLeft: idx !== 0 ? "4px" : 0 }}
              >
                <ElProgress
                  striped
                  striped-flow
                  duration={curScore.value === idx ? 6 : 0}
                  percentage={curScore.value >= idx ? 100 : 0}
                  color={color}
                  stroke-width={10}
                  show-text={false}
                />
                <p
                  class="text-center"
                  style={{ color: curScore.value === idx ? color : "" }}
                >
                  {text}
                </p>
              </div>
            ))}
          </div>
        </>
      ),
      closeCallBack: () => (pwdForm.newPwd = ""),
      beforeSure: done => {
        return ruleFormRef.value.validate(valid => {
          if (valid) {
            return userAPI.resetPassword(row.id, pwdForm.newPwd).then(() => {
              done();
              onSearch();
            });
          }
        });
      }
    });
  }

  async function handleRole(row) {
    const ids = (await userAPI.getRoleIds(row.id)).data ?? [];
    dialogService.open({
      title: `分配 ${row.username} 用户的角色`,
      props: {
        formInline: {
          username: row?.username ?? "",
          nickname: row?.nickname ?? "",
          roleOptions: roleOptions.value ?? [],
          ids
        }
      },
      width: "400px",
      draggable: true,
      fullscreen: deviceDetection(),
      fullscreenIcon: true,
      closeOnClickModal: false,
      contentRenderer: () => h(UserRoleForm),
      beforeSure: (done, { options }) => {
        const curData = options.props.formInline as RoleFormItemProps;
        return userAPI
          .assignRoleToUser({ id: row.id, roleIDs: curData.ids })
          .then(() => {
            done();
            onSearch();
          });
      }
    });
  }

  function handleIdentities(row) {
    dialogService.open({
      title: `查看 ${row.username} 绑定的第三方`,
      width: "880px",
      draggable: true,
      alignCenter: true,
      hideFooter: true,
      closeOnClickModal: false,
      closeOnPressEscape: false,
      fullscreen: deviceDetection(),
      fullscreenIcon: true,
      contentRenderer: () =>
        h(UserIdentityList, {
          userId: row.id,
          username: row.username,
          nickname: row.nickname
        })
    });
  }

  async function loadSourceOptions() {
    try {
      const res = await userAPI.getUserSources();
      sourceOptions.value = Array.isArray(res?.data) ? res.data : [];
    } catch {
      sourceOptions.value = [];
    }
  }

  function openImportDialog() {
    dialogService.open({
      title: "批量导入用户",
      width: "560px",
      draggable: true,
      alignCenter: true,
      hideFooter: true,
      closeOnClickModal: false,
      fullscreen: deviceDetection(),
      fullscreenIcon: true,
      contentRenderer: () =>
        h(UserImportForm, {
          onSuccess: () => onSearch()
        })
    });
  }

  onMounted(async () => {
    treeLoading.value = true;
    onSearch();
    loadSourceOptions();

    const { data } = await deptAPI.getDepts();
    higherDeptOptions.value = handleTree(data);
    treeData.value = handleTree(data);
    treeLoading.value = false;

    roleOptions.value = (await roleAPI.getRolesOption()).data;
  });

  return {
    appliedDepartment,
    applied,
    form,
    sourceOptions,
    sourceLabelMap,
    loading,
    dataList,
    treeData,
    treeLoading,
    selectedNum,
    pagination,
    switchLoadMap,
    deviceDetection,
    onSearch,
    resetForm,
    onbatchDel,
    onBatchChangeStatus,
    openBatchRoleDialog,
    openBatchDeptDialog,
    openDialog,
    openImportDialog,
    onTreeSelect,
    handleDelete,
    handleReset,
    handleRole,
    handleIdentities,
    onChange,
    tableSort,
    handleSizeChange,
    onSelectionCancel,
    handleCurrentChange,
    handleSelectionChange
  };
}
