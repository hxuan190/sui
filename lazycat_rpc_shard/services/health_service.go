package services

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	commonCtx "github.com/alphabatem/common/context"
	"github.com/rs/zerolog/log"
)

const HEALTH_SERVICE_SVC = "health_service_svc"

type HealthService struct {
	commonCtx.DefaultService

	ledgerSvc       *LedgerService
	stateSvc        *StateService
	txExecSvc       *TransactionExecutionService
	subscriptionSvc *SubscriptionService
	movePackageSvc  *MovePackageService
	nameSvc         *NameService
	sigVerifySvc    *SignatureVerificationService
	dealerSvc       *DealerService
	checkpointSvc   *CheckpointService

	healthChecks     map[string]*ServiceHealth
	healthCheckMu    sync.RWMutex
	lastHealthCheck  time.Time
	healthCheckCount atomic.Uint64
}

type ServiceHealth struct {
	Name            string
	Status          string
	LastCheck       time.Time
	LastSuccess     time.Time
	LastFailure     time.Time
	FailureCount    int
	SuccessCount    int
	ResponseTime    time.Duration
	ErrorMessage    string
	Dependencies    []string
	DependencyStats map[string]string
}

func (svc *HealthService) Id() string {
	return HEALTH_SERVICE_SVC
}

func (svc *HealthService) Configure(ctx *commonCtx.Context) error {
	svc.healthChecks = make(map[string]*ServiceHealth)
	return svc.DefaultService.Configure(ctx)
}

func (svc *HealthService) Start() error {
	svc.ledgerSvc = svc.Service(LEDGER_SVC).(*LedgerService)
	svc.stateSvc = svc.Service(STATE_SVC).(*StateService)
	svc.txExecSvc = svc.Service(TRANSACTION_EXECUTION_SVC).(*TransactionExecutionService)
	svc.subscriptionSvc = svc.Service(SUBSCRIPTION_SVC).(*SubscriptionService)
	svc.movePackageSvc = svc.Service(MOVE_PACKAGE_SVC).(*MovePackageService)
	svc.nameSvc = svc.Service(NAME_SERVICE_SVC).(*NameService)
	svc.sigVerifySvc = svc.Service(SIGNATURE_VERIFICATION_SVC).(*SignatureVerificationService)
	svc.dealerSvc = svc.Service(DEALER_SVC).(*DealerService)
	svc.checkpointSvc = svc.Service(CHECKPOINT_SVC).(*CheckpointService)

	svc.initializeHealthChecks()

	go svc.healthCheckWorker()

	log.Info().Msg("HealthService started")
	return nil
}

func (svc *HealthService) Shutdown() {
	log.Info().Msg("HealthService shutting down")
}

func (svc *HealthService) initializeHealthChecks() {
	services := []string{
		"LedgerService",
		"StateService",
		"TransactionExecutionService",
		"SubscriptionService",
		"MovePackageService",
		"NameService",
		"SignatureVerificationService",
		"DealerService",
		"CheckpointService",
	}

	svc.healthCheckMu.Lock()
	defer svc.healthCheckMu.Unlock()

	for _, name := range services {
		svc.healthChecks[name] = &ServiceHealth{
			Name:            name,
			Status:          "unknown",
			LastCheck:       time.Now(),
			DependencyStats: make(map[string]string),
		}
	}
}

func (svc *HealthService) healthCheckWorker() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	svc.performHealthChecks()

	for range ticker.C {
		svc.performHealthChecks()
	}
}

func (svc *HealthService) performHealthChecks() {
	svc.healthCheckCount.Add(1)
	svc.lastHealthCheck = time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	svc.checkLedgerService(ctx)
	svc.checkStateService(ctx)
	svc.checkTransactionExecutionService(ctx)
	svc.checkSubscriptionService(ctx)
	svc.checkMovePackageService(ctx)
	svc.checkNameService(ctx)
	svc.checkSignatureVerificationService(ctx)
	svc.checkDealerService(ctx)
	svc.checkCheckpointService(ctx)

	log.Debug().
		Uint64("check_count", svc.healthCheckCount.Load()).
		Msg("Health checks completed")
}

func (svc *HealthService) checkLedgerService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "LedgerService",
		LastCheck:       start,
		Dependencies:    []string{"DealerService", "CheckpointService"},
		DependencyStats: make(map[string]string),
	}

	if svc.ledgerSvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("LedgerService", health)
		return
	}

	health.Status = "healthy"
	health.LastSuccess = time.Now()
	health.ResponseTime = time.Since(start)

	svc.updateHealth("LedgerService", health)
}

func (svc *HealthService) checkStateService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "StateService",
		LastCheck:       start,
		Dependencies:    []string{"DealerService"},
		DependencyStats: make(map[string]string),
	}

	if svc.stateSvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("StateService", health)
		return
	}

	health.Status = "healthy"
	health.LastSuccess = time.Now()
	health.ResponseTime = time.Since(start)

	svc.updateHealth("StateService", health)
}

func (svc *HealthService) checkTransactionExecutionService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "TransactionExecutionService",
		LastCheck:       start,
		Dependencies:    []string{"FullnodePool"},
		DependencyStats: make(map[string]string),
	}

	if svc.txExecSvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("TransactionExecutionService", health)
		return
	}

	health.Status = "healthy"
	health.LastSuccess = time.Now()
	health.ResponseTime = time.Since(start)

	svc.updateHealth("TransactionExecutionService", health)
}

func (svc *HealthService) checkSubscriptionService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "SubscriptionService",
		LastCheck:       start,
		Dependencies:    []string{"CheckpointService"},
		DependencyStats: make(map[string]string),
	}

	if svc.subscriptionSvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("SubscriptionService", health)
		return
	}

	health.Status = "healthy"
	health.LastSuccess = time.Now()
	health.ResponseTime = time.Since(start)

	if svc.subscriptionSvc.activeSubscriptions.Load() > 0 {
		health.DependencyStats["active_subscriptions"] = string(rune(svc.subscriptionSvc.activeSubscriptions.Load()))
	}

	svc.updateHealth("SubscriptionService", health)
}

func (svc *HealthService) checkMovePackageService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "MovePackageService",
		LastCheck:       start,
		Dependencies:    []string{"DealerService"},
		DependencyStats: make(map[string]string),
	}

	if svc.movePackageSvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("MovePackageService", health)
		return
	}

	health.Status = "healthy"
	health.LastSuccess = time.Now()
	health.ResponseTime = time.Since(start)

	svc.updateHealth("MovePackageService", health)
}

func (svc *HealthService) checkNameService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "NameService",
		LastCheck:       start,
		Dependencies:    []string{"StateService"},
		DependencyStats: make(map[string]string),
	}

	if svc.nameSvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("NameService", health)
		return
	}

	health.Status = "healthy"
	health.LastSuccess = time.Now()
	health.ResponseTime = time.Since(start)

	svc.updateHealth("NameService", health)
}

func (svc *HealthService) checkSignatureVerificationService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "SignatureVerificationService",
		LastCheck:       start,
		Dependencies:    []string{},
		DependencyStats: make(map[string]string),
	}

	if svc.sigVerifySvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("SignatureVerificationService", health)
		return
	}

	health.Status = "healthy"
	health.LastSuccess = time.Now()
	health.ResponseTime = time.Since(start)

	svc.updateHealth("SignatureVerificationService", health)
}

func (svc *HealthService) checkDealerService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "DealerService",
		LastCheck:       start,
		Dependencies:    []string{"ShardNodes"},
		DependencyStats: make(map[string]string),
	}

	if svc.dealerSvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("DealerService", health)
		return
	}

	shardStatus := svc.dealerSvc.GetShardStatus()
	if shardCount, ok := shardStatus["shard_count"].(int); ok && shardCount > 0 {
		health.Status = "healthy"
		health.LastSuccess = time.Now()
	} else {
		health.Status = "degraded"
		health.ErrorMessage = "no shards available"
	}

	health.ResponseTime = time.Since(start)

	svc.updateHealth("DealerService", health)
}

func (svc *HealthService) checkCheckpointService(ctx context.Context) {
	start := time.Now()
	health := &ServiceHealth{
		Name:            "CheckpointService",
		LastCheck:       start,
		Dependencies:    []string{},
		DependencyStats: make(map[string]string),
	}

	if svc.checkpointSvc == nil {
		health.Status = "unavailable"
		health.ErrorMessage = "service not initialized"
		svc.updateHealth("CheckpointService", health)
		return
	}

	checkpoint, err := svc.checkpointSvc.GetLatestCheckpoint(ctx)
	if err != nil {
		health.Status = "degraded"
		health.ErrorMessage = err.Error()
		health.LastFailure = time.Now()
	} else {
		health.Status = "healthy"
		health.LastSuccess = time.Now()
		if checkpoint != nil {
			health.DependencyStats["latest_checkpoint"] = string(rune(checkpoint.SequenceNumber))
		}
	}

	health.ResponseTime = time.Since(start)

	svc.updateHealth("CheckpointService", health)
}

func (svc *HealthService) updateHealth(name string, health *ServiceHealth) {
	svc.healthCheckMu.Lock()
	defer svc.healthCheckMu.Unlock()

	if existing, ok := svc.healthChecks[name]; ok {
		if health.Status == "healthy" {
			existing.SuccessCount++
		} else {
			existing.FailureCount++
		}
	}

	svc.healthChecks[name] = health
}

func (svc *HealthService) GetHealth(serviceName string) *ServiceHealth {
	svc.healthCheckMu.RLock()
	defer svc.healthCheckMu.RUnlock()

	if health, ok := svc.healthChecks[serviceName]; ok {
		return health
	}

	return &ServiceHealth{
		Name:   serviceName,
		Status: "unknown",
	}
}

func (svc *HealthService) GetAllHealth() map[string]*ServiceHealth {
	svc.healthCheckMu.RLock()
	defer svc.healthCheckMu.RUnlock()

	result := make(map[string]*ServiceHealth, len(svc.healthChecks))
	for name, health := range svc.healthChecks {
		result[name] = health
	}

	return result
}

func (svc *HealthService) IsHealthy() bool {
	svc.healthCheckMu.RLock()
	defer svc.healthCheckMu.RUnlock()

	for _, health := range svc.healthChecks {
		if health.Status == "unavailable" {
			return false
		}
	}

	return true
}

func (svc *HealthService) GetOverallStatus() string {
	svc.healthCheckMu.RLock()
	defer svc.healthCheckMu.RUnlock()

	hasUnavailable := false
	hasDegraded := false

	for _, health := range svc.healthChecks {
		if health.Status == "unavailable" {
			hasUnavailable = true
		} else if health.Status == "degraded" {
			hasDegraded = true
		}
	}

	if hasUnavailable {
		return "unhealthy"
	}
	if hasDegraded {
		return "degraded"
	}

	return "healthy"
}
