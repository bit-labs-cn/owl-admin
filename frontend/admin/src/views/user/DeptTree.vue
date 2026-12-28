<script setup lang="ts">
import { useRenderIcon } from "@bit-labs.cn/owl-ui/ui";
import { ref, computed, watch, getCurrentInstance } from "vue";

import Folder from "@iconify-icons/ri/folder-3-line";
import Building from "@iconify-icons/ri/building-4-line";
import More2Fill from "@iconify-icons/ri/more-2-fill";
import ExpandIcon from "./svg/expand.svg?component";
import UnExpandIcon from "./svg/unexpand.svg?component";

interface Tree {
  id: number;
  name: string;
  highlight?: boolean;
  children?: Tree[];
}

defineProps({
  treeLoading: Boolean,
  treeData: Array
});

const emit = defineEmits(["tree-select"]);

const treeRef = ref();
const directoryOpen = ref(false);
const selectedDepartment = ref("");
const isExpand = ref(true);
const searchValue = ref("");
const highlightMap = ref({});
const { proxy } = getCurrentInstance();
const defaultProps = {
  children: "children",
  label: "name"
};
const buttonClass = computed(() => [
  "!h-[20px]",
  "!text-sm",
  "reset-margin"
]);

const filterNode = (value: string, data: Tree) => {
  if (!value) return true;
  return data.name.includes(value);
};

function nodeClick(value) {
  const nodeId = value.$treeNodeId;
  highlightMap.value[nodeId] = highlightMap.value[nodeId]?.highlight
    ? Object.assign({ id: nodeId }, highlightMap.value[nodeId], {
        highlight: false
      })
    : Object.assign({ id: nodeId }, highlightMap.value[nodeId], {
        highlight: true
      });
  Object.values(highlightMap.value).forEach((v: Tree) => {
    if (v.id !== nodeId) {
      v.highlight = false;
    }
  });
  selectedDepartment.value = highlightMap.value[nodeId]?.highlight ? value.name : "";
  directoryOpen.value = false;
  emit(
    "tree-select",
    highlightMap.value[nodeId]?.highlight
      ? Object.assign({ ...value, selected: true })
      : Object.assign({ ...value, selected: false })
  );
}

function toggleRowExpansionAll(status) {
  isExpand.value = status;
  const nodes = (proxy.$refs["treeRef"] as any).store._getAllNodes();
  for (let i = 0; i < nodes.length; i++) {
    nodes[i].expanded = status;
  }
}

function onTreeReset() {
  selectedDepartment.value = "";
  highlightMap.value = {};
  searchValue.value = "";
  toggleRowExpansionAll(true);
}

watch(searchValue, val => {
  treeRef.value!.filter(val);
});

defineExpose({ onTreeReset });
</script>

<template>
  <div v-loading="treeLoading" class="department-tree owl-surface">
    <h3>部门目录</h3>
    <button
      class="directory-toggle"
      type="button"
      :aria-expanded="directoryOpen"
      @click="directoryOpen = !directoryOpen"
    >
      <IconifyIconOffline :icon="Building" />
      <span>{{ selectedDepartment || "全部部门" }}</span>
      {{ directoryOpen ? "收起" : "选择部门" }}
    </button>
    <div class="flex items-center h-[34px]">
      <el-input
        v-model="searchValue"
        aria-label="部门名称"
        placeholder="搜索部门"
        clearable
      >
        <template #suffix>
          <el-icon class="el-input__icon">
            <IconifyIconOffline
              v-show="searchValue.length === 0"
              icon="ri:search-line"
            />
          </el-icon>
        </template>
      </el-input>
      <el-dropdown :hide-on-click="false">
        <IconifyIconOffline
          class="w-[28px] cursor-pointer"
          width="18px"
          :icon="More2Fill"
        />
        <template #dropdown>
          <el-dropdown-menu>
            <el-dropdown-item>
              <OwlButton
                :intent="isExpand ? 'collapse' : 'expand'"
                :class="buttonClass"
                link
                type="primary"
                :icon="useRenderIcon(isExpand ? ExpandIcon : UnExpandIcon)"
                @click="toggleRowExpansionAll(isExpand ? false : true)"
              >
                {{ isExpand ? "折叠全部" : "展开全部" }}
              </OwlButton>
            </el-dropdown-item>
          </el-dropdown-menu>
        </template>
      </el-dropdown>
    </div>
    <el-divider />
    <el-scrollbar class="department-nodes">
      <el-tree
        ref="treeRef"
        :data="treeData"
        node-key="id"
        :props="defaultProps"
        default-expand-all
        :expand-on-click-node="false"
        :filter-node-method="filterNode"
        @node-click="nodeClick"
      >
        <template #default="{ node, data }">
          <div
            :class="[
              'rounded',
              'flex',
              'items-center',
              'select-none',
              'hover:text-primary',
              searchValue.trim().length > 0 &&
                node.label.includes(searchValue) &&
                'text-primary',
              highlightMap[node.id]?.highlight ? 'dark:text-primary' : ''
            ]"
            :style="{
              color: highlightMap[node.id]?.highlight
                ? 'var(--el-color-primary)'
                : '',
              background: highlightMap[node.id]?.highlight
                ? 'var(--el-color-primary-light-9)'
                : 'transparent'
            }"
          >
            <IconifyIconOffline
              :class="data.type === 1 || node.level === 1 ? 'department-icon' : 'folder-icon'"
              :icon="
                data.type === 1 || node.level === 1
                  ? Building
                  : Folder
              "
            />
            <span class="!w-[120px] !truncate" :title="node.label">
              {{ node.label }}
            </span>
          </div>
        </template>
      </el-tree>
    </el-scrollbar>
  </div>
</template>

<style lang="scss" scoped>
.department-tree {
  display: flex;
  flex-direction: column;
  flex: 0 0 220px;
  min-width: 0;
  padding: 18px 14px;
  h3 {
    font-size: var(--owl-text-md);
    font-weight: 600;
    color: var(--el-text-color-primary);
  }
  gap: 12px;
}
.department-icon { color: var(--owl-link); }
.folder-icon { color: var(--owl-stat-warning); }
.department-nodes {
  flex: 1;
  min-height: 0;
}
:deep(.el-tree-node__content) {
  min-height: 34px;
  border-radius: 7px;
  svg {
    margin-right: 6px;
  }
}

:deep(.el-divider) {
  margin: 0;
}

:deep(.el-tree) {
  --el-tree-bg-color: var(--owl-surface);
  --el-tree-node-hover-bg-color: var(--el-fill-color-light);
}
.directory-toggle { display: none; }
@media (max-width: 1000px), (max-height: 660px) {
  .department-tree {
    flex: none;
    h3 { display: none; }
    .directory-toggle {
      display: flex;
      align-items: center;
      gap: 8px;
      width: 100%;
      cursor: pointer;
      font-size: 13px;
      color: var(--owl-link);
      span {
        flex: 1;
        text-align: left;
        color: var(--el-text-color-primary);
        text-overflow: ellipsis;
        white-space: nowrap;
        overflow: hidden;
      }
    }
    .directory-toggle[aria-expanded="false"] ~ :not(.el-loading-mask) { display: none; }
    .department-nodes { flex: none; height: min(200px, 26dvh); }
    padding-block: 10px;
    gap: 8px;
  }
}
</style>
