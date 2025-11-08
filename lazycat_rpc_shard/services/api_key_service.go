package services

import (
	"sync"
	"time"

	"github.com/alphabatem/common/context"
	"github.com/hxuan190/guppy_rpc/models"
	"github.com/hxuan190/guppy_rpc/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ApiKeyRequest struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Plan      string `json:"plan"`
	RateLimit int    `json:"rate_limit,omitempty"`
}

const API_KEY_SVC = "api_key_svc"

type ApiKeyService struct {
	context.DefaultService

	cache      map[string]*models.ApiKey
	cacheMu    sync.RWMutex
	rateLimits map[string]*time.Time
	limitMu    sync.RWMutex
	mustAuth   bool

	db *SQLiteService
}

func (svc *ApiKeyService) Id() string {
	return API_KEY_SVC
}

func (svc *ApiKeyService) Configure(ctx *context.Context) error {

	svc.cache = make(map[string]*models.ApiKey)
	svc.rateLimits = make(map[string]*time.Time)
	svc.mustAuth = false

	return svc.DefaultService.Configure(ctx)
}

func (svc *ApiKeyService) Start() error {
	svc.db = svc.Service(SQLITE_SVC).(*SQLiteService)
	if err := svc.LoadCache(); err != nil {
		return err
	}
	return nil
}

func (s *ApiKeyService) SetMustAuth(mustAuth bool) {
	s.mustAuth = mustAuth
}

func (s *ApiKeyService) RateLimitMiddleware() fiber.Handler {
	return func(c *fiber.Ctx) error {
		key := c.Query("key")

		if s.mustAuth && key == "" {
			return utils.ResponseUnauthorized(c)
		}

		apiKey, err := s.Show(key)
		if err != nil {
			return utils.ResponseUnauthorized(c)
		}

		if s.IsRateLimited(apiKey.Key, apiKey.RateLimit) {
			return utils.NewTooManyRequestsError(nil, "Too Many Requests")
		}

		return c.Next()
	}
}

func (s *ApiKeyService) IsRateLimited(key string, rateLimit int) bool {
	now := time.Now()
	timeout := time.Minute / time.Duration(rateLimit)

	s.limitMu.RLock()
	lastActionTime, exists := s.rateLimits[key]
	s.limitMu.RUnlock()

	if exists && now.Sub(*lastActionTime) < timeout {
		return true
	}

	s.limitMu.Lock()
	defer s.limitMu.Unlock()

	s.rateLimits[key] = &now
	return false
}

func (s *ApiKeyService) Create(req *ApiKeyRequest) error {
	key := req.Key
	if key == "" {
		key = uuid.Must(uuid.NewV7()).String()
	}

	planConfig := models.GetPlanConfig(models.PlanType(req.Plan))

	rateLimit := planConfig.RateLimit
	if req.RateLimit > 0 {
		rateLimit = req.RateLimit
	}

	apiKey := &models.ApiKey{
		Key:       key,
		Name:      req.Name,
		Plan:      string(req.Plan),
		RateLimit: rateLimit,
		Active:    true,
	}

	if err := s.db.DB().Create(apiKey).Error; err != nil {
		return utils.NewInternalError(err, "Failed to create API key")
	}

	s.cacheMu.Lock()
	s.cache[key] = apiKey
	s.cacheMu.Unlock()

	return nil
}

func (s *ApiKeyService) Show(key string) (*models.ApiKey, error) {
	s.cacheMu.RLock()
	if cached, ok := s.cache[key]; ok {
		s.cacheMu.RUnlock()
		return cached, nil
	}
	s.cacheMu.RUnlock()

	var apiKey models.ApiKey
	if err := s.db.DB().Where("key = ? AND active = ?", key, true).First(&apiKey).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, utils.NewNotFoundError(err, "API key not found")
		}
		return nil, utils.NewInternalError(err, "Failed to fetch API key")
	}

	s.cacheMu.Lock()
	s.cache[key] = &apiKey
	s.cacheMu.Unlock()

	return &apiKey, nil
}

func (s *ApiKeyService) Update(req ApiKeyRequest) error {
	planConfig := models.GetPlanConfig(models.PlanType(req.Plan))

	rateLimit := planConfig.RateLimit
	if req.RateLimit > 0 {
		rateLimit = req.RateLimit
	}

	updates := map[string]interface{}{
		"name":       req.Name,
		"plan":       string(req.Plan),
		"rate_limit": rateLimit,
	}

	result := s.db.DB().Model(&models.ApiKey{}).Where("key = ?", req.Key).Updates(updates)
	if result.Error != nil {
		return utils.NewInternalError(result.Error, "Failed to update API key")
	}
	if result.RowsAffected == 0 {
		return utils.NewNotFoundError(nil, "API key not found")
	}

	s.cacheMu.Lock()
	delete(s.cache, req.Key)
	s.cacheMu.Unlock()

	return nil
}

func (s *ApiKeyService) Delete(key string) error {
	result := s.db.DB().Where("key = ?", key).Delete(&models.ApiKey{})
	if result.Error != nil {
		return utils.NewInternalError(result.Error, "Failed to delete API key")
	}
	if result.RowsAffected == 0 {
		return utils.NewNotFoundError(nil, "API key not found")
	}

	s.cacheMu.Lock()
	delete(s.cache, key)
	s.cacheMu.Unlock()

	return nil
}

func (s *ApiKeyService) List(limit, offset int) ([]models.ApiKey, error) {
	var keys []models.ApiKey
	query := s.db.DB()

	if limit > 0 {
		query = query.Limit(limit).Offset(offset)
	}

	if err := query.Find(&keys).Error; err != nil {
		return nil, utils.NewInternalError(err, "Failed to list API keys")
	}
	return keys, nil
}

func (s *ApiKeyService) updateLastUsed(key string) {
	s.db.DB().Exec("UPDATE api_keys SET last_used_at = ? WHERE key = ?", time.Now(), key)
}

func (s *ApiKeyService) LoadCache() error {
	// Load only active keys into cache
	var keys []models.ApiKey
	if err := s.db.DB().Where("active = ?", true).Find(&keys).Error; err != nil {
		return utils.NewInternalError(err, "Failed to load API keys")
	}

	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()

	for i := range keys {
		s.cache[keys[i].Key] = &keys[i]
	}
	return nil
}
