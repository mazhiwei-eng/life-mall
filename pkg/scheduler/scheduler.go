package scheduler
//定时任务调度器
import (
	"context"
	"life-mall/pkg/log"
	"go.uber.org/zap"
	"sync"
	"time"
)
//job 定义了一个定时任务的结构体，包含任务名称、执行间隔、是否在启动时立即执行以及任务函数。
type Job struct {
	Name       string
	Interval   time.Duration
	RunOnStart bool
	Fn         func(ctx context.Context) error
}
// Scheduler 是一个定时任务调度器，负责管理和执行注册的定时任务。
type Scheduler struct {
	logger *log.Logger
	mu     sync.Mutex
	jobs   []Job
	cancel context.CancelFunc
	wg     sync.WaitGroup
}
// NewScheduler 创建一个新的 Scheduler 实例，并初始化日志记录器。
func NewScheduler(logger *log.Logger) *Scheduler {
	return &Scheduler{
		logger: logger,
	}
}
// Register 方法用于注册一个新的定时任务。它接收任务名称、执行间隔、是否在启动时立即执行以及任务函数作为参数。
func (s *Scheduler) Register(name string, interval time.Duration, runOnStart bool, fn func(ctx context.Context) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs = append(s.jobs, Job{
		Name:       name,
		Interval:   interval,
		RunOnStart: runOnStart,
		Fn:         fn,
	})
}
// Start 方法启动调度器，开始执行注册的定时任务。它会为每个任务创建一个独立的 goroutine，并在上下文取消时停止所有任务。
func (s *Scheduler) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.cancel = cancel
	jobs := make([]Job, len(s.jobs))
	copy(jobs, s.jobs)
	s.mu.Unlock()

	for _, job := range jobs {
		s.wg.Add(1)
		go s.runJob(runCtx, job)
	}
	s.logger.Info("background scheduler started", zap.Int("job_count", len(jobs)))
	<-runCtx.Done()
	return nil
}
// Stop 方法停止调度器，取消所有正在运行的任务，并等待它们完成。
func (s *Scheduler) Stop(_ context.Context) error {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
	s.logger.Info("background scheduler stopped gracefully")
	return nil
}
// runJob 方法在独立的 goroutine 中执行指定的定时任务。它会根据任务的执行间隔定期调用任务函数，并处理可能的错误和 panic。
func (s *Scheduler) runJob(ctx context.Context, job Job) {
	defer s.wg.Done()
	execute := func() {
		defer func() {
			if r := recover(); r != nil {
				s.logger.Error("scheduled job panicked", zap.String("job", job.Name), zap.Any("recover", r))
			}
		}()
		if err := job.Fn(ctx); err != nil {
			s.logger.Warn("scheduled job error", zap.String("job", job.Name), zap.Error(err))
		}
	}

	if job.RunOnStart {
		execute()
	}
// 使用 time.Ticker 定时执行任务函数，根据任务的执行间隔触发执行。
	ticker := time.NewTicker(job.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			execute()
		}
	}
}
