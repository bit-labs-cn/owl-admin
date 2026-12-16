package service

import (
	"context"
	"time"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl-admin/app-sms/service/sms_provider"
)

// StatusItem 状态分布项
type StatusItem struct {
	Status string `json:"status"`
	Label  string `json:"label"`
	Count  int64  `json:"count"`
}

// DashboardData 看板数据
type DashboardData struct {
	TotalToday               int64                     `json:"totalToday"`
	SentToday                int64                     `json:"sentToday"`
	FailedToday              int64                     `json:"failedToday"`
	DeliveredToday           int64                     `json:"deliveredToday"`
	SuccessToday             int64                     `json:"successToday"`
	CostToday                float64                   `json:"costToday"`
	SuccessRateToday         float64                   `json:"successRateToday"`
	MonthTotal               int64                     `json:"monthTotal"`
	MonthSuccess             int64                     `json:"monthSuccess"`
	MonthFailed              int64                     `json:"monthFailed"`
	MonthCost                float64                   `json:"monthCost"`
	Providers                []string                  `json:"providers"`
	DailyStats               []repository.DailyStat    `json:"dailyStats"`
	ProviderStats            []repository.ProviderStat `json:"providerStats"`
	StatusToday              []StatusItem              `json:"statusToday"`
	DailyStatsUnavailable    bool                      `json:"dailyStatsUnavailable,omitempty"`
	ProviderStatsUnavailable bool                      `json:"providerStatsUnavailable,omitempty"`
	Warnings                 []string                  `json:"warnings,omitempty"`
}

type DashboardService struct {
	messageRepo  repository.MessageRepositoryInterface
	providerRepo repository.ProviderRepositoryInterface
}

func NewDashboardService(
	messageRepo repository.MessageRepositoryInterface,
	providerRepo repository.ProviderRepositoryInterface,
) *DashboardService {
	return &DashboardService{messageRepo: messageRepo, providerRepo: providerRepo}
}

func (s *DashboardService) Get(ctx context.Context) (*DashboardData, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	tomorrow := today.AddDate(0, 0, 1)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	repo := s.messageRepo.WithContext(ctx)
	todayAgg, err := repo.AggregateByDateRange(today, tomorrow)
	if err != nil {
		return nil, err
	}
	monthAgg, err := repo.AggregateByDateRange(monthStart, tomorrow)
	if err != nil {
		return nil, err
	}

	data := &DashboardData{
		TotalToday:     todayAgg.Total,
		SentToday:      todayAgg.Sent,
		FailedToday:    todayAgg.Failed,
		DeliveredToday: todayAgg.Delivered,
		SuccessToday:   todayAgg.Sent + todayAgg.Delivered,
		CostToday:      todayAgg.Cost,
		MonthTotal:     monthAgg.Total,
		MonthSuccess:   monthAgg.Sent + monthAgg.Delivered,
		MonthFailed:    monthAgg.Failed,
		MonthCost:      monthAgg.Cost,
		Providers:      sms_provider.All(),
		StatusToday: []StatusItem{
			{Status: model.MessageStatusDelivered, Label: "已送达", Count: todayAgg.Delivered},
			{Status: model.MessageStatusSent, Label: "已发送", Count: todayAgg.Sent},
			{Status: model.MessageStatusFailed, Label: "失败", Count: todayAgg.Failed},
			{Status: model.MessageStatusSending, Label: "发送中", Count: todayAgg.Sending},
			{Status: model.MessageStatusPending, Label: "待发送", Count: todayAgg.Pending},
		},
	}
	if data.TotalToday > 0 {
		data.SuccessRateToday = float64(data.SuccessToday) / float64(data.TotalToday) * 100
	}

	dailyStats, err := repo.DailyStats(14)
	if err != nil {
		data.DailyStatsUnavailable = true
		data.Warnings = append(data.Warnings, "近 14 天趋势数据暂不可用")
	} else {
		data.DailyStats = dailyStats
	}

	thirtyDaysAgo := now.AddDate(0, 0, -30)
	providerStats, err := repo.ProviderStats(thirtyDaysAgo, now)
	if err != nil {
		data.ProviderStatsUnavailable = true
		data.Warnings = append(data.Warnings, "近 30 天服务商分布暂不可用")
	} else {
		data.ProviderStats = providerStats
	}

	return data, nil
}
