package model

import (
	"time"

	"bit-labs.cn/owl-admin/app/tenant"
)

type LoginLog struct {
	tenant.Owned
	Id        int        `json:"id,string" gorm:"primaryKey"`
	Ip        string     `json:"ip" gorm:"column:ip"`
	LoginTime string     `json:"loginTime" gorm:"column:login_time;type:string;size:19"`
	UserId    int        `json:"userId" gorm:"column:user_id;index"`
	UserName  string     `json:"userName" gorm:"column:user_name"`
	UserType  string     `json:"userType" gorm:"column:user_type"`
	UserAgent string     `json:"userAgent" gorm:"column:user_agent"`
	CreatedAt *time.Time `json:"createdAt,omitempty"`
}

func (i LoginLog) TableName() string {
	return "admin_login_log"
}
