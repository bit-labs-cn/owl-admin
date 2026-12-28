/**
 * owl-admin 管理端按钮权限标识。
 * 与后端 `app/route/api.go` 中 RouteInfoBuilder 生成的 permission 严格一致：
 * `admin:<moduleEn>:<处理函数名>`。
 */
export const ADMIN_PERMS = {
  identity: {
    clients: "admin:oauth-client:Retrieve",
    create: "admin:oauth-client:Create",
    update: "admin:oauth-client:Update",
    reset: "admin:oauth-client:ResetSecret",
    remove: "admin:oauth-client:Delete",
    grants: "admin:oauth-grant:Retrieve",
    revoke: "admin:oauth-grant:Revoke",
    clearRevoked: "admin:oauth-grant:ClearRevoked",
    revokeAll: "admin:oauth-grant:RevokeAllByClient",
    sessions: "admin:oauth-grant:ListSSOSessions",
    logout: "admin:oauth-grant:RevokeSSOSession",
    logoutAll: "admin:oauth-grant:RevokeAllSSOSessions"
  },
  user: {
    create: "admin:user:Create",
    update: "admin:user:Update",
    delete: "admin:user:Delete",
    changeStatus: "admin:user:ChangeStatus",
    batchDelete: "admin:user:BatchDelete",
    batchChangeStatus: "admin:user:BatchChangeStatus",
    batchAssignRoles: "admin:user:BatchAssignRoles",
    batchAssignDept: "admin:user:BatchAssignDept",
    resetPassword: "admin:user:ResetPassword",
    assignRoles: "admin:user:AssignRolesToUser",
    getRoleIds: "admin:user:GetRoleIdsByUserId",
    getIdentities: "admin:user:GetIdentitiesByUserID",
    import: "admin:user:Import",
    importTemplate: "admin:user:ImportTemplate",
    exportImportErrors: "admin:user:ExportImportErrors"
  },
  role: {
    create: "admin:role:Create",
    update: "admin:role:Update",
    delete: "admin:role:Delete",
    changeStatus: "admin:role:ChangeStatus",
    getUsers: "admin:role:GetUsersByRoleID",
    getMenuIds: "admin:role:GetRoleMenuIDs",
    assignMenus: "admin:role:AssignMenusToRole",
    saveDataScope: "admin:role:SaveDataScope"
  },
  userGroup: {
    create: "admin:userGroup:Create",
    update: "admin:userGroup:Update",
    delete: "admin:userGroup:Delete",
    changeStatus: "admin:userGroup:ChangeStatus",
    getUsers: "admin:userGroup:GetUsersByGroupID",
    getUserIds: "admin:userGroup:GetUserIDsByGroupID"
  },
  dept: {
    retrieve: "admin:dept:Retrieve",
    create: "admin:dept:Create",
    update: "admin:dept:Update",
    delete: "admin:dept:Delete"
  },
  position: {
    create: "admin:position:Create",
    update: "admin:position:Update",
    delete: "admin:position:Delete",
    changeStatus: "admin:position:ChangeStatus"
  },
  setting: {
    update: "admin:setting:Update"
  },
  appVersion: {
    create: "admin:app-version:Create",
    update: "admin:app-version:Update",
    delete: "admin:app-version:Delete",
    changeStatus: "admin:app-version:ChangeStatus",
    upload: "admin:app-version:Upload"
  },
  legal: {
    createDocument: "admin:legal:CreateDocument",
    updateDocument: "admin:legal:UpdateDocument",
    deleteDocument: "admin:legal:DeleteDocument",
    createVersion: "admin:legal:CreateVersion",
    updateVersion: "admin:legal:UpdateVersion",
    deleteVersion: "admin:legal:DeleteVersion",
    publishVersion: "admin:legal:PublishVersion",
    createScene: "admin:legal:CreateScene",
    updateScene: "admin:legal:UpdateScene",
    deleteScene: "admin:legal:DeleteScene"
  },
  event: {
    retryOutbox: "admin:event:RetryOutbox",
    outboxDetail: "admin:event:OutboxDetail",
    inboxDetail: "admin:event:InboxDetail",
    cleanup: "admin:event:Cleanup",
    cleanupConsumers: "admin:event:CleanupConsumers"
  },
  monitor: {
    loginLogs: "admin:monitor:LoginLogs",
    operationLogs: "admin:monitor:OperationLogs"
  },
  server: {
    snapshot: "admin:server:Snapshot"
  },
  password: {
    generate: "admin:password:Generate",
    hash: "admin:password:Hash"
  },
  scheduler: {
    list: "admin:scheduler:RetrieveJobs",
    detail: "admin:scheduler:JobDetail",
    create: "admin:scheduler:CreateJob",
    update: "admin:scheduler:UpdateJob",
    delete: "admin:scheduler:DeleteJob",
    changeStatus: "admin:scheduler:ChangeStatus",
    trigger: "admin:scheduler:TriggerJob",
    runs: "admin:scheduler:RetrieveRuns",
    runDetail: "admin:scheduler:RunDetail",
    retryRun: "admin:scheduler:RetryRun",
    cancelRun: "admin:scheduler:CancelRun",
    cleanup: "admin:scheduler:CleanupRuns",
    previewCron: "admin:scheduler:PreviewCron",
    stats: "admin:scheduler:Stats",
    actions: "admin:scheduler:RetrieveActions",
    actionOptions: "admin:scheduler:ActionOptions"
  },
  tenant: {
    list: "admin:tenant:Retrieve",
    detail: "admin:tenant:Detail",
    create: "admin:tenant:Create",
    update: "admin:tenant:Update",
    delete: "admin:tenant:Delete",
    changeStatus: "admin:tenant:ChangeStatus",
    members: "admin:tenant:ListMembers",
    upsertMember: "admin:tenant:UpsertMember",
    removeMember: "admin:tenant:RemoveMember",
    setAdmin: "admin:tenant:SetAdmin"
  },
  tenantManager: {
    list: "admin:tenant-manager:Retrieve",
    options: "admin:tenant-manager:Options",
    create: "admin:tenant-manager:Create",
    update: "admin:tenant-manager:Update",
    changeStatus: "admin:tenant-manager:ChangeStatus",
    delete: "admin:tenant-manager:Delete"
  }
} as const;

/**
 * 通知中心按钮权限标识。
 *
 * 通知已并入 admin 子应用，权限标识统一是 `admin:<moduleEn>:<处理函数名>`。
 * moduleEn 保留 notify- 前缀，避免与 admin 自身模块重名。
 */
export const NOTIFY_PERMS = {
  announcement: {
    readState: "admin:announcement:ReadState",
    create: "admin:announcement:Create",
    update: "admin:announcement:Update",
    delete: "admin:announcement:Delete",
    publish: "admin:announcement:Publish",
    offline: "admin:announcement:Offline"
  },
  type: {
    create: "admin:notify-type:Create",
    update: "admin:notify-type:Update",
    delete: "admin:notify-type:Delete"
  },
  template: {
    create: "admin:notify-template:Create",
    update: "admin:notify-template:Update",
    delete: "admin:notify-template:Delete",
    preview: "admin:notify-template:Preview"
  },
  delivery: {
    detail: "admin:notify-delivery:Detail",
    retry: "admin:notify-delivery:Retry"
  },
  message: {
    detail: "admin:notify-message:Detail"
  },
  schedule: {
    cancel: "admin:notify-schedule:Cancel",
    sendNow: "admin:notify-schedule:SendNow",
    retry: "admin:notify-schedule:Retry"
  },
  send: {
    send: "admin:notify-send:Send"
  }
} as const;
