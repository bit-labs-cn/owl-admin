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
	TotalToday       int64                     `json:"totalToday"`
	SentToday        int64                     `json:"sentToday"`
	FailedToday      int64                     `json:"failedToday"`
	DeliveredToday   int64                     `json:"deliveredToday"`
	SuccessToday     int64                     `json:"successToday"`
	CostToday        float64                   `json:"costToday"`
	SuccessRateToday float64                   `json:"successRateToday"`
	MonthTotal       int64                     `json:"monthTotal"`
	MonthSuccess     int64                     `json:"monthSuccess"`
	MonthFailed      int64                     `json:"monthFailed"`
	MonthCost        float64                   `json:"monthCost"`
	Providers        []string                  `json:"providers"`
	DailyStats       []repository.DailyStat    `json:"dailyStats"`
	ProviderStats    []repository.ProviderStat `json:"providerStats"`
	StatusToday      []StatusItem              `json:"statusToday"`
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
	data := &DashboardData{}

	data.TotalToday, _ = repo.CountByDateRange(today, tomorrow)
	data.SentToday, _ = repo.CountByStatusAndDateRange(model.MessageStatusSent, today, tomorrow)
	data.FailedToday, _ = repo.CountByStatusAndDateRange(model.MessageStatusFailed, today, tomorrow)
	data.DeliveredToday, _ = repo.CountByStatusAndDateRange(model.MessageStatusDelivered, today, tomorrow)
	data.SuccessToday = data.SentToday + data.DeliveredToday
	data.CostToday, _ = repo.SumCostByDateRange(today, tomorrow)
	if data.TotalToday > 0 {
		data.SuccessRateToday = float64(data.SuccessToday) / float64(data.TotalToday) * 100
	}

	pendingToday, _ := repo.CountByStatusAndDateRange(model.MessageStatusPending, today, tomorrow)
	sendingToday, _ := repo.CountByStatusAndDateRange(model.MessageStatusSending, today, tomorrow)
	data.StatusToday = []StatusItem{
		{Status: model.MessageStatusDelivered, Label: "已送达", Count: data.DeliveredToday},
		{Status: model.MessageStatusSent, Label: "已发送", Count: data.SentToday},
		{Status: model.MessageStatusFailed, Label: "失败", Count: data.FailedToday},
		{Status: model.MessageStatusSending, Label: "发送中", Count: sendingToday},
		{Status: model.MessageStatusPending, Label: "待发送", Count: pendingToday},
	}

	data.MonthTotal, _ = repo.CountByDateRange(monthStart, tomorrow)
	monthSent, _ := repo.CountByStatusAndDateRange(model.MessageStatusSent, monthStart, tomorrow)
	monthDelivered, _ := repo.CountByStatusAndDateRange(model.MessageStatusDelivered, monthStart, tomorrow)
	data.MonthSuccess = monthSent + monthDelivered
	data.MonthFailed, _ = repo.CountByStatusAndDateRange(model.MessageStatusFailed, monthStart, tomorrow)
	data.MonthCost, _ = repo.SumCostByDateRange(monthStart, tomorrow)

	data.Providers = sms_provider.All()
	data.DailyStats, _ = repo.DailyStats(14)
	thirtyDaysAgo := now.AddDate(0, 0, -30)
	data.ProviderStats, _ = repo.ProviderStats(thirtyDaysAgo, now)

	return data, nil
}
