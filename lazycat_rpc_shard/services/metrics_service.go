package services

import (
	"sync"
	"sync/atomic"
	"time"

	commonCtx "github.com/alphabatem/common/context"
	"github.com/rs/zerolog/log"
)

const METRICS_SERVICE_SVC = "metrics_service_svc"

type MetricsService struct {
	commonCtx.DefaultService

	requestMetrics  map[string]*ServiceMetrics
	metricsM        sync.RWMutex
	startTime       time.Time
	totalRequests   atomic.Uint64
	totalErrors     atomic.Uint64
	totalSuccesses  atomic.Uint64
	totalLatencyMs  atomic.Uint64
	metricsSnapshot *MetricsSnapshot
}

type ServiceMetrics struct {
	ServiceName     string
	RequestCount    uint64
	SuccessCount    uint64
	ErrorCount      uint64
	TotalLatencyMs  uint64
	AvgLatencyMs    float64
	MinLatencyMs    uint64
	MaxLatencyMs    uint64
	LastRequestTime time.Time
	ErrorRate       float64
	RequestsPerSec  float64
}

type MetricsSnapshot struct {
	Timestamp      time.Time
	Uptime         time.Duration
	TotalRequests  uint64
	TotalSuccesses uint64
	TotalErrors    uint64
	AvgLatencyMs   float64
	RequestsPerSec float64
	ErrorRate      float64
	Services       map[string]*ServiceMetrics
}

func (svc *MetricsService) Id() string {
	return METRICS_SERVICE_SVC
}

func (svc *MetricsService) Configure(ctx *commonCtx.Context) error {
	svc.requestMetrics = make(map[string]*ServiceMetrics)
	svc.startTime = time.Now()
	return svc.DefaultService.Configure(ctx)
}

func (svc *MetricsService) Start() error {
	go svc.metricsWorker()

	log.Info().Msg("MetricsService started")
	return nil
}

func (svc *MetricsService) Shutdown() {
	log.Info().
		Uint64("total_requests", svc.totalRequests.Load()).
		Uint64("total_successes", svc.totalSuccesses.Load()).
		Uint64("total_errors", svc.totalErrors.Load()).
		Msg("MetricsService shutting down")
}

func (svc *MetricsService) metricsWorker() {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		svc.captureSnapshot()
		svc.logMetrics()
	}
}

func (svc *MetricsService) captureSnapshot() {
	svc.metricsM.RLock()
	defer svc.metricsM.RUnlock()

	totalReqs := svc.totalRequests.Load()
	totalSucc := svc.totalSuccesses.Load()
	totalErrs := svc.totalErrors.Load()
	totalLat := svc.totalLatencyMs.Load()

	uptime := time.Since(svc.startTime)
	uptimeSec := uptime.Seconds()

	snapshot := &MetricsSnapshot{
		Timestamp:      time.Now(),
		Uptime:         uptime,
		TotalRequests:  totalReqs,
		TotalSuccesses: totalSucc,
		TotalErrors:    totalErrs,
		Services:       make(map[string]*ServiceMetrics),
	}

	if totalReqs > 0 {
		snapshot.AvgLatencyMs = float64(totalLat) / float64(totalReqs)
		snapshot.ErrorRate = float64(totalErrs) / float64(totalReqs) * 100
	}

	if uptimeSec > 0 {
		snapshot.RequestsPerSec = float64(totalReqs) / uptimeSec
	}

	for name, metrics := range svc.requestMetrics {
		snapshot.Services[name] = &ServiceMetrics{
			ServiceName:     metrics.ServiceName,
			RequestCount:    metrics.RequestCount,
			SuccessCount:    metrics.SuccessCount,
			ErrorCount:      metrics.ErrorCount,
			TotalLatencyMs:  metrics.TotalLatencyMs,
			AvgLatencyMs:    metrics.AvgLatencyMs,
			MinLatencyMs:    metrics.MinLatencyMs,
			MaxLatencyMs:    metrics.MaxLatencyMs,
			LastRequestTime: metrics.LastRequestTime,
			ErrorRate:       metrics.ErrorRate,
			RequestsPerSec:  metrics.RequestsPerSec,
		}
	}

	svc.metricsSnapshot = snapshot
}

func (svc *MetricsService) logMetrics() {
	snapshot := svc.GetSnapshot()
	if snapshot == nil {
		return
	}

	log.Info().
		Dur("uptime", snapshot.Uptime).
		Uint64("total_requests", snapshot.TotalRequests).
		Uint64("total_successes", snapshot.TotalSuccesses).
		Uint64("total_errors", snapshot.TotalErrors).
		Float64("avg_latency_ms", snapshot.AvgLatencyMs).
		Float64("requests_per_sec", snapshot.RequestsPerSec).
		Float64("error_rate", snapshot.ErrorRate).
		Msg("Metrics snapshot")
}

func (svc *MetricsService) RecordRequest(serviceName string, latencyMs uint64, success bool) {
	svc.totalRequests.Add(1)
	svc.totalLatencyMs.Add(latencyMs)

	if success {
		svc.totalSuccesses.Add(1)
	} else {
		svc.totalErrors.Add(1)
	}

	svc.metricsM.Lock()
	defer svc.metricsM.Unlock()

	metrics, exists := svc.requestMetrics[serviceName]
	if !exists {
		metrics = &ServiceMetrics{
			ServiceName:  serviceName,
			MinLatencyMs: latencyMs,
			MaxLatencyMs: latencyMs,
		}
		svc.requestMetrics[serviceName] = metrics
	}

	metrics.RequestCount++
	metrics.TotalLatencyMs += latencyMs
	metrics.LastRequestTime = time.Now()

	if success {
		metrics.SuccessCount++
	} else {
		metrics.ErrorCount++
	}

	if latencyMs < metrics.MinLatencyMs {
		metrics.MinLatencyMs = latencyMs
	}
	if latencyMs > metrics.MaxLatencyMs {
		metrics.MaxLatencyMs = latencyMs
	}

	if metrics.RequestCount > 0 {
		metrics.AvgLatencyMs = float64(metrics.TotalLatencyMs) / float64(metrics.RequestCount)
		metrics.ErrorRate = float64(metrics.ErrorCount) / float64(metrics.RequestCount) * 100

		timeSinceStart := time.Since(svc.startTime).Seconds()
		if timeSinceStart > 0 {
			metrics.RequestsPerSec = float64(metrics.RequestCount) / timeSinceStart
		}
	}
}

func (svc *MetricsService) GetMetrics(serviceName string) *ServiceMetrics {
	svc.metricsM.RLock()
	defer svc.metricsM.RUnlock()

	if metrics, ok := svc.requestMetrics[serviceName]; ok {
		return &ServiceMetrics{
			ServiceName:     metrics.ServiceName,
			RequestCount:    metrics.RequestCount,
			SuccessCount:    metrics.SuccessCount,
			ErrorCount:      metrics.ErrorCount,
			TotalLatencyMs:  metrics.TotalLatencyMs,
			AvgLatencyMs:    metrics.AvgLatencyMs,
			MinLatencyMs:    metrics.MinLatencyMs,
			MaxLatencyMs:    metrics.MaxLatencyMs,
			LastRequestTime: metrics.LastRequestTime,
			ErrorRate:       metrics.ErrorRate,
			RequestsPerSec:  metrics.RequestsPerSec,
		}
	}

	return nil
}

func (svc *MetricsService) GetAllMetrics() map[string]*ServiceMetrics {
	svc.metricsM.RLock()
	defer svc.metricsM.RUnlock()

	result := make(map[string]*ServiceMetrics, len(svc.requestMetrics))
	for name, metrics := range svc.requestMetrics {
		result[name] = &ServiceMetrics{
			ServiceName:     metrics.ServiceName,
			RequestCount:    metrics.RequestCount,
			SuccessCount:    metrics.SuccessCount,
			ErrorCount:      metrics.ErrorCount,
			TotalLatencyMs:  metrics.TotalLatencyMs,
			AvgLatencyMs:    metrics.AvgLatencyMs,
			MinLatencyMs:    metrics.MinLatencyMs,
			MaxLatencyMs:    metrics.MaxLatencyMs,
			LastRequestTime: metrics.LastRequestTime,
			ErrorRate:       metrics.ErrorRate,
			RequestsPerSec:  metrics.RequestsPerSec,
		}
	}

	return result
}

func (svc *MetricsService) GetSnapshot() *MetricsSnapshot {
	svc.metricsM.RLock()
	defer svc.metricsM.RUnlock()

	if svc.metricsSnapshot == nil {
		return nil
	}

	return &MetricsSnapshot{
		Timestamp:      svc.metricsSnapshot.Timestamp,
		Uptime:         svc.metricsSnapshot.Uptime,
		TotalRequests:  svc.metricsSnapshot.TotalRequests,
		TotalSuccesses: svc.metricsSnapshot.TotalSuccesses,
		TotalErrors:    svc.metricsSnapshot.TotalErrors,
		AvgLatencyMs:   svc.metricsSnapshot.AvgLatencyMs,
		RequestsPerSec: svc.metricsSnapshot.RequestsPerSec,
		ErrorRate:      svc.metricsSnapshot.ErrorRate,
		Services:       svc.metricsSnapshot.Services,
	}
}

func (svc *MetricsService) ResetMetrics(serviceName string) {
	svc.metricsM.Lock()
	defer svc.metricsM.Unlock()

	if serviceName == "" {
		svc.requestMetrics = make(map[string]*ServiceMetrics)
		svc.totalRequests.Store(0)
		svc.totalSuccesses.Store(0)
		svc.totalErrors.Store(0)
		svc.totalLatencyMs.Store(0)
		svc.startTime = time.Now()
		log.Info().Msg("All metrics reset")
	} else {
		delete(svc.requestMetrics, serviceName)
		log.Info().Str("service", serviceName).Msg("Service metrics reset")
	}
}

func (svc *MetricsService) GetUptime() time.Duration {
	return time.Since(svc.startTime)
}

func (svc *MetricsService) GetTotalRequests() uint64 {
	return svc.totalRequests.Load()
}

func (svc *MetricsService) GetTotalErrors() uint64 {
	return svc.totalErrors.Load()
}

func (svc *MetricsService) GetTotalSuccesses() uint64 {
	return svc.totalSuccesses.Load()
}

func (svc *MetricsService) GetErrorRate() float64 {
	total := svc.totalRequests.Load()
	if total == 0 {
		return 0
	}
	errors := svc.totalErrors.Load()
	return float64(errors) / float64(total) * 100
}

func (svc *MetricsService) GetAverageLatency() float64 {
	total := svc.totalRequests.Load()
	if total == 0 {
		return 0
	}
	latency := svc.totalLatencyMs.Load()
	return float64(latency) / float64(total)
}
