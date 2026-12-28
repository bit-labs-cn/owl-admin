# 管理端列表与表单

参考 `src/views/dept`。页面维护数据、动作与权限，布局按公共名称提供控件实现。不要导入某个布局的组件、样式或私有钩子。

## 表格

列表排版遵循[默认布局的列表层级](../../../../owl-ui/docs/05-layout-theme-and-runtime-config.md#默认布局的列表层级)。用户和角色列表将常用动作直接展示，低频动作放进“更多”。菜单入口按子动作权限的并集显示，每一项单独鉴权，删除前用可读名称确认。

在 `OwlTableBar` 的默认作用域插槽中使用 `OwlTable`，传入插槽返回的 `size` 和 `dynamicColumns`。标题、工具按钮、筛选条件分别放在 `#title`、`#buttons`、`#filters`。同页多列表切换放在标题位。使用 `OwlSearchBar`、`OwlButton`，基础字段可用 Element Plus。

## 页面空间与分页

主列表根节点使用 `owl-list-page`，`OwlTable` 设置 `height="100%"`，让工具栏、批量操作区和分页自然占据各自的空间。不要额外估算 `offsetBottom`。字典的并列面板增加 `owl-list-split`，子页签面板使用 `owl-list-pane`。独立内容卡片使用 `owl-surface`。参考 `src/views/user`、`src/views/dict` 和 `src/views/legal`。

主列表使用 `@bit-labs.cn/owl-ui/ui` 导出的 `DEFAULT_PAGE_SIZE` 初始化分页。筛选项使用可读占位符和 `aria-label`，将搜索绑定在表单提交事件上，方便键盘操作。树表保持原来的层级与展开操作。行业色和明暗偏好见 [默认布局配置](../../../../owl-ui/docs/05-layout-theme-and-runtime-config.md)。

工具栏、表单和弹窗按钮按[共享动作规范](../../../../owl-ui/docs/05-layout-theme-and-runtime-config.md#默认布局的表单和操作)指定 intent。行操作使用 `<OwlAction action="edit" label="编辑" @click="openEditor(row)" />` 等带操作名称的按钮，外层按实际动作使用 `Perms`。需要解释业务含义的动作显示文字。角色的菜单权限与数据权限在右侧抽屉编辑，切换页签后对应的保存按钮放在固定底栏。

## 弹窗

在 setup 中从 `@bit-labs.cn/owl-ui/ui` 导入并调用 `useDialog()`。通过 `open` 打开独立表单。表单暴露 `getRef()` 与 `getFormData()`。提交前校验，通过后读取表单数据并请求后端，成功才关闭和刷新。启用 `sureBtnLoading` 时在失败或校验不通过时调用 `closeLoading()`。

声明式弹窗使用 `OwlDialog`，抽屉使用 `OwlDrawer`。使用 `confirmation.confirm` 或 `confirmation.prompt` 完成确认和输入，消息使用 `notify` 或 `message`。各控件仍按后端动作绑定 `Perms` 或 `v-perms`。

使用回调式校验时，beforeSure 返回 form.validate 的结果，校验通过的回调也要返回保存请求。仅在保存成功后调用 done，避免在接口返回前解除按钮的提交状态。共享组件和响应式规则参见 [默认布局的表单和操作](../../../../owl-ui/docs/05-layout-theme-and-runtime-config.md#默认布局的表单和操作)。

## 页面示例

- 发送通知按接收范围、通知内容、渠道、时间和预览分区。接收人数由估算接口提供，已选对象可直接移除。渠道不可用时在对应区域提示跳过，站内信不可撤回的提醒放在底部发送操作旁。

- 定时任务和执行记录共用调度汇总。仅在具有定时任务汇总权限时查询，取数失败或无权时保留列表及其总数。汇总不受当前列表翻页影响。
- 用户、用户组和角色管理共用 `DirectorySummary`、`DirectoryViews` 和 `AppliedFilters`。宽屏从卡片标题位切换状态，窄屏改用状态下拉框。筛选标签只在最新请求成功后更新，移除一项后从第一页查询。部门和来源使用可读名称。
- 用户管理使用 `#aside` 放置部门目录。窄屏显示当前部门，选择后收起目录。用户、角色、用户组将名称和账号或编码合并到同一列，保留各自的查询字段。
- 租户与租户授权参考 `src/views/tenant`。定时任务把汇总放在列表标题与表格之间，详情分为任务信息、调度规则和执行情况。通知接收人的条件和外部联系人编辑区根据弹窗可用宽度换行。
- 角色编辑参考 `src/views/role/RoleForm.vue`。表单校验未通过时保持打开。提交函数等待校验和接口完成，保存成功后关闭并刷新。
- 操作日志详情参考 `src/views/operation-log/OperationLogDetail.vue`。运行概况参考 `src/views/event/workbench/index.vue`，指标卡参考短信子系统的 `views/dashboard/index.vue`。

## 验证

核对无权限、空列表、提交失败、重复点击和窄屏场景。点击遮罩和按 Esc 都不关闭，正文滚动时标题与按钮保持可见。
