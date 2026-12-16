package event

// TenantCreated 在租户及初始管理员创建事务内发布，携带新租户上下文供业务子系统初始化基础数据。
const TenantCreated = "admin.tenant.created"
