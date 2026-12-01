package service

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Yogdunana/StarByte/backend/internal/audit/dto"
	"github.com/Yogdunana/StarByte/backend/internal/audit/model"
	"github.com/Yogdunana/StarByte/backend/internal/audit/repo"
	"github.com/Yogdunana/StarByte/backend/pkg/config"
	"github.com/Yogdunana/StarByte/backend/pkg/events"
	"github.com/Yogdunana/StarByte/backend/pkg/logger"
	"github.com/Yogdunana/StarByte/backend/pkg/response"
	"github.com/Yogdunana/StarByte/backend/pkg/storage"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	// defaultAuditQueueSize bounds how many audit entries may wait for a worker.
	defaultAuditQueueSize = 1024
	// defaultAuditWorkers is the number of concurrent async audit writers.
	defaultAuditWorkers = 2
	// auditWriteTimeout bounds a single async write so a stuck DB call cannot
	// block a worker forever.
	auditWriteTimeout = 5 * time.Second
)

// AuditService 审计日志服务（含 Issue 要求的 AuditLogger 能力）
type AuditService interface {
	Log(ctx context.Context, entry *model.AuditEntry) error
	LogAsync(ctx context.Context, entry *model.AuditEntry) error
	Query(ctx context.Context, req *dto.ListAuditLogRequest) ([]dto.AuditLogListResponse, int64, error)
	GetByID(ctx context.Context, id uuid.UUID) (*dto.AuditLogResponse, error)
	Export(ctx context.Context, req *dto.ExportAuditLogRequest) ([]byte, string, error)
	Archive(ctx context.Context, beforeDays int) (*dto.ArchiveResponse, error)
	Trace(ctx context.Context, entityType, entityID string, req *dto.TraceQueryRequest) ([]dto.AuditTraceItem, int64, error)
	Report(ctx context.Context, req *dto.ReportRequest) (*dto.ReportResponse, []byte, string, error)
	ListArchives(ctx context.Context, req *dto.ArchiveListRequest) ([]dto.ArchiveListItem, int64, error)
	PullArchive(ctx context.Context, id uuid.UUID, req *dto.ArchiveListRequest) (*dto.ArchivePullResponse, error)
}

type minioUploader func(cfg *config.MinIOConfig, objectName string, data []byte, contentType string) error

type auditService struct {
	auditRepo repo.AuditRepo
	minioCfg  *config.MinIOConfig
	uploadFn  minioUploader
	store     storage.ObjectStorage

	// 异步写入使用有界队列 + 固定 worker，避免每个请求起一个 goroutine。
	queueOnce sync.Once
	queue     chan *model.AuditEntry
	queueSize int
	workers   int
	dropped   atomic.Uint64
}

func NewAuditService(auditRepo repo.AuditRepo, minioCfg *config.MinIOConfig) AuditService {
	return NewAuditServiceWithStore(auditRepo, minioCfg, nil)
}

func NewAuditServiceWithStore(auditRepo repo.AuditRepo, minioCfg *config.MinIOConfig, store storage.ObjectStorage) AuditService {
	return &auditService{
		auditRepo: auditRepo,
		minioCfg:  minioCfg,
		uploadFn:  uploadToMinIO,
		store:     store,
	}
}

func (s *auditService) Log(ctx context.Context, entry *model.AuditEntry) error {
	if entry == nil {
		return nil
	}
	return s.auditRepo.Create(ctx, toAuditLog(entry))
}

func (s *auditService) LogAsync(ctx context.Context, entry *model.AuditEntry) error {
	if entry == nil {
		return nil
	}
	select {
	case s.ensureQueue() <- entry:
		return nil
	default:
		// 队列已满：丢弃并计数，避免请求路径被审计写入反压或无限起协程。
		n := s.dropped.Add(1)
		if n == 1 || n%100 == 0 {
			logger.Warn("audit log: queue full, entry dropped",
				zap.Uint64("dropped_total", n))
		}
		return nil
	}
}

func (s *auditService) ensureQueue() chan *model.AuditEntry {
	s.queueOnce.Do(func() {
		size := s.queueSize
		if size <= 0 {
			size = defaultAuditQueueSize
		}
		workers := s.workers
		if workers <= 0 {
			workers = defaultAuditWorkers
		}
		if s.queue == nil {
			s.queue = make(chan *model.AuditEntry, size)
		}
		for i := 0; i < workers; i++ {
			go s.worker(s.queue)
		}
	})
	return s.queue
}

func (s *auditService) worker(ch <-chan *model.AuditEntry) {
	for entry := range ch {
		ctx, cancel := context.WithTimeout(context.Background(), auditWriteTimeout)
		if err := s.Log(ctx, entry); err != nil {
			logger.Error("audit log: async write failed", zap.Error(err))
		}
		cancel()
	}
}

func (s *auditService) Query(ctx context.Context, req *dto.ListAuditLogRequest) ([]dto.AuditLogListResponse, int64, error) {
	params := toListParams(req.UserID, req.Username, req.Action, req.Module, req.Keyword, req.IPAddress, req.Method, req.StartTime, req.EndTime)
	params.Page = req.Page
	params.PageSize = req.PageSize
	logs, total, err := s.auditRepo.List(ctx, params)
	if err != nil {
		return nil, 0, fmt.Errorf("query audit logs: %w", err)
	}
	result := make([]dto.AuditLogListResponse, 0, len(logs))
	for _, log := range logs {
		result = append(result, toListResponse(log))
	}
	return result, total, nil
}

func (s *auditService) GetByID(ctx context.Context, id uuid.UUID) (*dto.AuditLogResponse, error) {
	log, err := s.auditRepo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get audit log: %w", err)
	}
	if log == nil {
		return nil, response.NewError(response.CodeAuditNotFound, "审计日志不存在")
	}
	resp := toDetailResponse(*log)
	return &resp, nil
}

// RegisterAuthEvents 订阅登录/登出事件并异步写入审计日志。
func RegisterAuthEvents(bus *events.EventBus, svc AuditService) {
	if bus == nil || svc == nil {
		return
	}
	bus.Subscribe(events.EventUserLogin, func(ctx context.Context, e events.Event) error {
		ev, ok := e.(events.UserLoginEvent)
		if !ok {
			return nil
		}
		return svc.LogAsync(ctx, &model.AuditEntry{
			UserID:       ev.UserID,
			Username:     ev.Username,
			RealName:     ev.RealName,
			Method:       "POST",
			Path:         "/api/v1/auth/login",
			Module:       "auth",
			Action:       model.ActionLogin,
			IPAddress:    ev.IP,
			UserAgent:    ev.UserAgent,
			ResponseCode: 200,
			Timestamp:    time.Now(),
		})
	})
	bus.Subscribe(events.EventUserLogout, func(ctx context.Context, e events.Event) error {
		ev, ok := e.(events.UserLogoutEvent)
		if !ok {
			return nil
		}
		return svc.LogAsync(ctx, &model.AuditEntry{
			UserID:       ev.UserID,
			Username:     ev.Username,
			RealName:     ev.RealName,
			Method:       "POST",
			Path:         "/api/v1/auth/logout",
			Module:       "auth",
			Action:       model.ActionLogout,
			IPAddress:    ev.IP,
			UserAgent:    ev.UserAgent,
			ResponseCode: 200,
			Timestamp:    time.Now(),
		})
	})
}
