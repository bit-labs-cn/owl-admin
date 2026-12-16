package service

import (
	"context"
	"sync"
	"time"

	"bit-labs.cn/owl-admin/app/tenant"
)

// Worker 轻量后台调度协程，负责到点的定时发送、超期待办标记与历史清理。
type Worker struct {
	svc     *NotificationService
	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func NewWorker(svc *NotificationService) *Worker {
	return &Worker{svc: svc}
}

// Start 启动后台调度协程。重复调用是幂等的；Stop 后允许再次 Start。
func (w *Worker) Start() {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.running = true
	w.wg.Add(1)
	w.mu.Unlock()

	go func() {
		defer w.wg.Done()
		w.loop(ctx)
	}()
}

// Stop 停止后台调度协程并等待当前任务退出。
func (w *Worker) Stop() {
	_ = w.StopWithContext(context.Background())
}

// StopWithContext 停止后台调度协程，并在 ctx 超时前等待退出。
func (w *Worker) StopWithContext(ctx context.Context) error {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return nil
	}
	cancel := w.cancel
	w.cancel = nil
	w.running = false
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (w *Worker) loop(ctx context.Context) {
	// 每 10 秒扫一次到点的定时发送任务，保证计划时间与实际发送时间的偏差在这一量级
	scheduleTick := time.NewTicker(10 * time.Second)
	// 每 30 秒扫描一次超期待办
	tick := time.NewTicker(30 * time.Second)
	// 每 24 小时执行一次历史归档清理
	day := time.NewTicker(24 * time.Hour)
	defer scheduleTick.Stop()
	defer tick.Stop()
	defer day.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-scheduleTick.C:
			w.run(ctx, w.dispatchSchedules)
		case <-tick.C:
			w.run(ctx, w.expireTodos)
		case <-day.C:
			w.run(ctx, w.cleanup)
		}
	}
}

func (w *Worker) run(ctx context.Context, work func(context.Context)) {
	err := tenant.Each(ctx, w.svc.db, func(ctx context.Context) error {
		work(ctx)
		return nil
	})
	if err != nil && w.svc.logger != nil {
		w.svc.logger.Error("notify: iterate tenants: ", err)
	}
}

// dispatchSchedules 领取到点的定时任务并发送。多实例部署时靠抢占式更新保证只发一次。
func (w *Worker) dispatchSchedules(ctx context.Context) {
	w.svc.DispatchDueSchedules(ctx, 20)
}

func (w *Worker) expireTodos(ctx context.Context) {
	if err := w.svc.messages.ExpireOverdueTodos(ctx, time.Now()); err == nil {
		w.svc.hub.Publish(ctx, PushEvent{
			PrincipalType: 1,
			PrincipalID:   0,
			Event:         "todo",
		})
	}
}

func (w *Worker) cleanup(ctx context.Context) {
	// 清理 180 天前的历史归档记录
	cutoff := time.Now().AddDate(0, 0, -180)
	_ = w.svc.messages.DeleteBefore(ctx, cutoff)
}
