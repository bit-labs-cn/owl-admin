<script setup lang="ts">
import { nextTick, ref, watch } from "vue";
import { DATA_SCOPE_CUSTOM, dataScopeOptions } from "./types";
import { deptAPI } from "../../api/dept";
import { ADMIN_PERMS } from "../../permissions";
import { hasPerms } from "@bit-labs.cn/owl-ui/utils/auth";
import { handleTree } from "@bit-labs.cn/owl-ui/utils/tree";

const dataScope = defineModel<number>("dataScope", { default: 0 });
const deptIds = defineModel<string[]>("deptIds", { default: () => [] });

const deptTreeRef = ref();
const deptTree = ref<unknown[]>([]);
const deptLoadError = ref("");
const canPickDept = hasPerms(ADMIN_PERMS.dept.retrieve);

function selectScope(value: number) {
  dataScope.value = value;
}

function syncDeptIds() {
  const keys = deptTreeRef.value?.getCheckedKeys(false) ?? [];
  deptIds.value = keys.map((id: string | number) => String(id));
}

async function loadDepts() {
  if (!canPickDept) {
    deptLoadError.value = "没有部门列表权限，无法选择自定义部门";
    return;
  }
  if (deptTree.value.length) {
    await nextTick();
    deptTreeRef.value?.setCheckedKeys(deptIds.value || []);
    return;
  }
  try {
    const { data } = await deptAPI.getDepts();
    deptTree.value = handleTree(data || []);
    await nextTick();
    deptTreeRef.value?.setCheckedKeys(deptIds.value || []);
  } catch {
    deptLoadError.value = "部门列表加载失败";
  }
}

watch(
  dataScope,
  value => {
    if (value === DATA_SCOPE_CUSTOM) {
      loadDepts();
    }
  },
  { immediate: true }
);
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-auto px-1">
    <p class="mb-3 text-sm text-[var(--el-text-color-secondary)]">
      未选择时，查看数据按全部数据处理。点一下即可选中。
    </p>
    <button
      v-for="item in dataScopeOptions"
      :key="item.value"
      type="button"
      class="scope-option"
      :class="{ 'is-active': dataScope === item.value }"
      @click="selectScope(item.value)"
    >
      {{ item.label }}
    </button>

    <div v-if="dataScope === DATA_SCOPE_CUSTOM" class="mt-3 min-h-0">
      <el-alert
        v-if="deptLoadError"
        :title="deptLoadError"
        type="warning"
        show-icon
        :closable="false"
      />
      <template v-else>
        <p class="mb-2 text-sm text-[var(--el-text-color-secondary)]">
          只包含勾选的部门，不自动带上下级。一个都不勾时看不到数据。
        </p>
        <el-tree
          ref="deptTreeRef"
          class="max-h-80 overflow-auto rounded border border-[var(--el-border-color)] p-2"
          :data="deptTree"
          show-checkbox
          check-strictly
          node-key="id"
          default-expand-all
          :props="{ label: 'name', children: 'children' }"
          @check="syncDeptIds"
        />
      </template>
    </div>
  </div>
</template>

<style scoped>
.scope-option {
  display: block;
  width: 100%;
  margin-bottom: 8px;
  padding: 10px 12px;
  text-align: left;
  cursor: pointer;
  border: 1px solid var(--el-border-color);
  border-radius: 6px;
  background: var(--el-fill-color-blank);
  color: var(--el-text-color-primary);
}

.scope-option.is-active {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
}
</style>
