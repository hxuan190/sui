package services

import (
	"bytes"
	"net/http"
	"os"
	"sync"
	"time"

	appContext "github.com/alphabatem/common/context"
	"github.com/bytedance/sonic"
	"github.com/rs/zerolog/log"
)

const BANDWIDTH_SVC = "bandwidth_svc"

type BandwidthService struct {
	appContext.DefaultService

	usageBuffer   map[string]*BandwidthUsage
	bufferMu      sync.RWMutex
	flushInterval time.Duration
	managementURL string
	internalKey   string
	trackChan     chan *BandwidthTrack
	stopChan      chan struct{}
}

type BandwidthUsage struct {
	APIKey         string `json:"api_key"`
	Method         string `json:"method"`
	ResponseSize   int64  `json:"response_size"`
	RequestCount   int64  `json:"request_count"`
	LastReportedAt time.Time
}

type BandwidthTrack struct {
	APIKey       string
	Method       string
	ResponseSize int64
}

type BandwidthReport struct {
	Timestamp time.Time         `json:"timestamp"`
	Usage     []*BandwidthUsage `json:"usage"`
}

func (svc *BandwidthService) Id() string {
	return BANDWIDTH_SVC
}

func (svc *BandwidthService) Configure(ctx *appContext.Context) error {
	svc.usageBuffer = make(map[string]*BandwidthUsage)
	svc.flushInterval = 30 * time.Second
	svc.managementURL = os.Getenv("MANAGEMENT_SERVICE_URL")
	svc.internalKey = os.Getenv("INTERNAL_API_KEY")
	svc.trackChan = make(chan *BandwidthTrack, 10000)
	svc.stopChan = make(chan struct{})

	flushInterval := os.Getenv("BANDWIDTH_FLUSH_INTERVAL")
	if flushInterval != "" {
		if duration, err := time.ParseDuration(flushInterval); err == nil {
			svc.flushInterval = duration
		}
	}

	return svc.DefaultService.Configure(ctx)
}

func (svc *BandwidthService) Start() error {
	go svc.trackLoop()
	go svc.flushLoop()
	log.Info().
		Str("flush_interval", svc.flushInterval.String()).
		Str("management_url", svc.managementURL).
		Int("channel_buffer", cap(svc.trackChan)).
		Msg("Bandwidth service started")
	return nil
}

func (svc *BandwidthService) Shutdown() {
	close(svc.stopChan)
	close(svc.trackChan)

	time.Sleep(100 * time.Millisecond)

	svc.flush()
	log.Info().Msg("Bandwidth service shutdown, final flush completed")
}

func (svc *BandwidthService) TrackRequest(apiKey, method string, responseSize int64) {
	select {
	case svc.trackChan <- &BandwidthTrack{
		APIKey:       apiKey,
		Method:       method,
		ResponseSize: responseSize,
	}:
	default:
		log.Warn().Msg("Bandwidth tracking channel full, dropping request")
	}
}

func (svc *BandwidthService) trackLoop() {
	for {
		select {
		case track, ok := <-svc.trackChan:
			if !ok {
				return
			}
			svc.processTrack(track)
		case <-svc.stopChan:
			return
		}
	}
}

func (svc *BandwidthService) processTrack(track *BandwidthTrack) {
	svc.bufferMu.Lock()
	defer svc.bufferMu.Unlock()

	usage, exists := svc.usageBuffer[track.APIKey]
	if !exists {
		usage = &BandwidthUsage{
			APIKey:         track.APIKey,
			Method:         track.Method,
			LastReportedAt: time.Now(),
		}
		svc.usageBuffer[track.APIKey] = usage
	}

	usage.ResponseSize += track.ResponseSize
	usage.RequestCount++
}

func (svc *BandwidthService) flushLoop() {
	ticker := time.NewTicker(svc.flushInterval)
	defer ticker.Stop()

	for range ticker.C {
		svc.flush()
	}
}

func (svc *BandwidthService) flush() {
	svc.bufferMu.Lock()
	if len(svc.usageBuffer) == 0 {
		svc.bufferMu.Unlock()
		return
	}

	usage := make([]*BandwidthUsage, 0, len(svc.usageBuffer))
	for _, u := range svc.usageBuffer {
		usage = append(usage, u)
	}
	svc.usageBuffer = make(map[string]*BandwidthUsage)
	svc.bufferMu.Unlock()

	if svc.managementURL == "" {
		log.Debug().
			Int("usage_count", len(usage)).
			Msg("No management URL configured, skipping bandwidth report")
		return
	}

	report := BandwidthReport{
		Timestamp: time.Now(),
		Usage:     usage,
	}

	if err := svc.sendReport(&report); err != nil {
		log.Error().Err(err).Msg("Failed to send bandwidth report")
		svc.bufferMu.Lock()
		for _, u := range usage {
			if existing, exists := svc.usageBuffer[u.APIKey]; exists {
				existing.ResponseSize += u.ResponseSize
				existing.RequestCount += u.RequestCount
			} else {
				svc.usageBuffer[u.APIKey] = u
			}
		}
		svc.bufferMu.Unlock()
	} else {
		log.Info().
			Int("api_keys", len(usage)).
			Msg("Bandwidth report sent successfully")
	}
}

func (svc *BandwidthService) sendReport(report *BandwidthReport) error {
	jsonData, err := sonic.Marshal(report)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", svc.managementURL+"/internal/bandwidth/report", bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+svc.internalKey)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return err
	}

	return nil
}

func (svc *BandwidthService) GetCurrentUsage() map[string]*BandwidthUsage {
	svc.bufferMu.RLock()
	defer svc.bufferMu.RUnlock()

	usage := make(map[string]*BandwidthUsage, len(svc.usageBuffer))
	for k, v := range svc.usageBuffer {
		usage[k] = &BandwidthUsage{
			APIKey:         v.APIKey,
			Method:         v.Method,
			ResponseSize:   v.ResponseSize,
			RequestCount:   v.RequestCount,
			LastReportedAt: v.LastReportedAt,
		}
	}
	return usage
}
