package dto

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"sync/atomic"
	"time"

	json "github.com/bytedance/sonic"
	"github.com/rs/zerolog/log"
)

type TaskMethod uint8

const (
	GetObjectTaskMethod TaskMethod = iota
	MultiGetObjectsTaskMethod
	GetObjectsByTypeTaskMethod
	GetOwnedObjectsTaskMethod
	GetCheckpointTaskMethod
	GetEventsTaskMethod
	UnknownTaskMethod
)

func (m TaskMethod) String() string {
	switch m {
	case GetObjectTaskMethod:
		return "sui_getObject"
	case MultiGetObjectsTaskMethod:
		return "sui_multiGetObjects"
	case GetObjectsByTypeTaskMethod:
		return "sui_getObjectsByType"
	case GetOwnedObjectsTaskMethod:
		return "sui_getOwnedObjects"
	case GetCheckpointTaskMethod:
		return "sui_getCheckpoint"
	case GetEventsTaskMethod:
		return "sui_getEvents"
	default:
		return "UNKNOWN"
	}
}

type TaskIDT [4]byte

func (id TaskIDT) String() string {
	return hex.EncodeToString(id[:])
}

func NewTaskID() TaskIDT {
	var id TaskIDT
	rand.Read(id[:])
	return id
}

type Task struct {
	ID        TaskIDT     `json:"id"`
	Method    TaskMethod  `json:"method"`
	Objects   []string    `json:"objects"`
	Opts      *SuiRPCOpts `json:"opts"`
	StartTime time.Time   `json:"startTime"`

	taskStatus taskStatus
}

type SuiRPCOpts struct {
	DataOptions *SuiObjectDataOptions `json:"dataOptions,omitempty"`
	Filter      *ObjectFilter         `json:"filter,omitempty"`
	Page        *Page                 `json:"page,omitempty"`
	Async       bool                  `json:"async"`
}

type nodeCount struct {
	ExpectedCount atomic.Uint64
	ReceivedCount atomic.Uint64
}

type taskStatus struct {
	outCh     chan []byte
	errCh     chan error
	done      atomic.Bool
	doneCh    chan struct{}
	createdAt time.Time

	expectedNodeCountResponse int
	nodeCountExpected         []uint64
	slotMask                  uint8

	nodeResponseCount  atomic.Uint64
	totalReceivedCount atomic.Uint64
	totalExpectedCount atomic.Uint64

	once sync.Once
	mu   sync.RWMutex
}

func NewTask(method TaskMethod, objects []string, opts *SuiRPCOpts) *Task {
	return &Task{
		ID:        NewTaskID(),
		Method:    method,
		Objects:   objects,
		Opts:      opts,
		StartTime: time.Now(),
		taskStatus: taskStatus{
			outCh:             make(chan []byte, 10_000),
			errCh:             make(chan error, 1),
			doneCh:            make(chan struct{}),
			createdAt:         time.Now(),
			nodeResponseCount: atomic.Uint64{},
		},
	}
}

func (t *Task) SetExpectedNodeResponseCount(expectedCount int) {
	if expectedCount == 0 {
		log.Error().Msg("Task::SetExpectedNodeResponseCount expectedCount is 0")
		return
	}

	t.taskStatus.mu.Lock()
	t.taskStatus.expectedNodeCountResponse = expectedCount
	t.taskStatus.mu.Unlock()
}

func (t *Task) InitNodesCounter(totalPeersCount int) {
	p := 2
	for p < totalPeersCount {
		p <<= 1
	}

	t.taskStatus.slotMask = uint8(p - 1)
	t.taskStatus.mu.Lock()
	t.taskStatus.nodeCountExpected = make([]uint64, p)
	t.taskStatus.mu.Unlock()
}

func (t *Task) AddTrack(nodeID uint8, expectedCount uint64) {
	slot := nodeID & t.taskStatus.slotMask

	t.taskStatus.mu.Lock()
	if t.taskStatus.nodeCountExpected[slot] == 0 {
		t.taskStatus.nodeCountExpected[slot] = expectedCount
		t.taskStatus.mu.Unlock()

		t.taskStatus.totalExpectedCount.Add(expectedCount)
		t.taskStatus.totalReceivedCount.Add(1)
		t.taskStatus.nodeResponseCount.Add(1)

		return
	}
	t.taskStatus.mu.Unlock()

	t.taskStatus.totalReceivedCount.Add(1)
}

func (t *Task) ReduceTotalExpected(nodeID uint8, diff uint64) {
	t.taskStatus.totalExpectedCount.Add(-diff)
	t.taskStatus.totalReceivedCount.Add(1)
}

func (t *Task) SetDone() {
	t.taskStatus.done.Store(true)
}

func (t *Task) Done() bool {
	return t.taskStatus.done.Load()
}

func (t *Task) CheckCounts() bool {
	return t.taskStatus.totalReceivedCount.Load() >= t.taskStatus.totalExpectedCount.Load()
}

func (t *Task) IsDone(currentPeersCount int) bool {
	if t.Done() {
		return false
	}

	t.taskStatus.mu.RLock()
	defer t.taskStatus.mu.RUnlock()
	activeNodeCount := min(currentPeersCount, t.taskStatus.expectedNodeCountResponse)
	allNodesAnswered := int(t.taskStatus.nodeResponseCount.Load()) >= activeNodeCount
	expectedCount := t.taskStatus.totalExpectedCount.Load()
	receivedAllMsgs := expectedCount > 0 && t.taskStatus.totalReceivedCount.Load() >= expectedCount
	done := allNodesAnswered && receivedAllMsgs

	log.Trace().
		Str("task_id", t.ID.String()).
		Uint64("nodeCount", t.taskStatus.nodeResponseCount.Load()).
		Int("activeNodeCount", activeNodeCount).
		Bool("allNodesAnswered", allNodesAnswered).
		Bool("receivedAllMsgs", receivedAllMsgs).
		Uint64("taskCount", t.taskStatus.totalReceivedCount.Load()).
		Uint64("taskTotal", expectedCount).
		Msg("IsDone::Trace")

	return done
}

func (t *Task) Count() uint64 {
	return t.taskStatus.totalReceivedCount.Load()
}

func (t *Task) Total() uint64 {
	return t.taskStatus.totalExpectedCount.Load()
}

func (t *Task) ResetCounter(nodeID uint8) {
	slot := nodeID & t.taskStatus.slotMask
	t.taskStatus.mu.RLock()
	expectedCount := t.taskStatus.nodeCountExpected[slot]
	t.taskStatus.mu.RUnlock()

	t.taskStatus.totalExpectedCount.Add(-expectedCount + 1)
	t.taskStatus.totalReceivedCount.Add(1)

	t.taskStatus.mu.Lock()
	t.taskStatus.nodeCountExpected[slot] = 0
	t.taskStatus.mu.Unlock()
}

func (t *Task) CloseTask() {
	t.taskStatus.once.Do(func() {
		t.SetDone()
		log.Debug().
			Str("task_id", t.ID.String()).
			Msg("CloseTask")
		close(t.taskStatus.doneCh)
	})
}

func (t *Task) SendErr(err error) {
	select {
	case <-t.taskStatus.doneCh:
		return
	case t.taskStatus.errCh <- err:
	default:
	}
}

func (t *Task) CreatedAt() time.Time {
	return t.taskStatus.createdAt
}

func (t *Task) Results() chan []byte {
	return t.taskStatus.outCh
}

func (t *Task) DoneCh() chan struct{} {
	return t.taskStatus.doneCh
}

func (t *Task) Errors() chan error {
	return t.taskStatus.errCh
}

func (t *Task) QueueResult(data []byte) {
	select {
	case t.taskStatus.outCh <- data:
	case <-t.taskStatus.doneCh:
		return
	}
}

func (t *Task) Encode() ([]byte, error) {
	return json.Marshal(t)
}

func (t *Task) Decode(data []byte) error {
	return json.Unmarshal(data, t)
}

func (t *Task) ObjectsHexPrefix() []string {
	dupMap := make(map[string]struct{})
	result := make([]string, 0, len(t.Objects))

	for _, objectID := range t.Objects {
		if len(objectID) < 5 || !hasHexPrefix(objectID) {
			continue
		}
		hexPrefix := objectID[2:4]
		if _, ok := dupMap[hexPrefix]; ok {
			continue
		}

		result = append(result, hexPrefix)
		dupMap[hexPrefix] = struct{}{}
	}

	return result
}

func hasHexPrefix(s string) bool {
	return len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X')
}

func (t *Task) GetObjectIDs() []string {
	return t.Objects
}

func (t *Task) GetDataOptions() *SuiObjectDataOptions {
	if t.Opts == nil {
		return DefaultSuiObjectDataOptions()
	}
	if t.Opts.DataOptions == nil {
		return DefaultSuiObjectDataOptions()
	}
	return t.Opts.DataOptions
}

func (t *Task) GetFilter() *ObjectFilter {
	if t.Opts == nil {
		return nil
	}
	return t.Opts.Filter
}

func (t *Task) GetPage() *Page {
	if t.Opts == nil {
		return NewPage(nil, nil)
	}
	if t.Opts.Page == nil {
		return NewPage(nil, nil)
	}
	return t.Opts.Page
}

func (t *Task) IsAsync() bool {
	if t.Opts == nil {
		return false
	}
	return t.Opts.Async
}
