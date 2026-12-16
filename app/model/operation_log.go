package model

type OperationLog struct {
	TenantID  string `json:"tenantId" gorm:"column:tenant_id;size:64;not null;default:'';index"`
	Id        int    `json:"id" gorm:"primaryKey"`
	UserId    int    `json:"userId" gorm:"column:user_id;index"`
	UserName  string `json:"userName" gorm:"column:user_name"`
	UserType  string `json:"userType" gorm:"column:user_type"`
	Method    string `json:"method" gorm:"column:method"`
	Path      string `json:"path" gorm:"column:path"`
	ApiName   string `json:"apiName" gorm:"column:api_name"`
	Status    int    `json:"status" gorm:"column:status"`
	CostMs    int    `json:"costMs" gorm:"column:cost_ms"`
	Ip        string `json:"ip" gorm:"column:ip"`
	UserAgent string `json:"userAgent" gorm:"column:user_agent"`
	ReqBody   string `json:"reqBody" gorm:"column:req_body;type:text"`
	CreatedAt int    `json:"createdAt" gorm:"column:created_at"`
}

func (i OperationLog) TableName() string {
	return "admin_operation_log"
}

// IsTenantOwned 标记操作日志按 tenant_id 归属到操作发生时的租户（平台全局态为 ""）。
func (i OperationLog) IsTenantOwned() bool {
	return true
}
