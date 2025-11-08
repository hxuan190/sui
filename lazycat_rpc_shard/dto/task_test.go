package dto

import (
	"sync"
	"testing"
	"time"
)

func TestNewTaskID(t *testing.T) {
	id1 := NewTaskID()
	id2 := NewTaskID()

	if id1 == id2 {
		t.Error("NewTaskID should generate unique IDs")
	}

	str := id1.String()
	if len(str) != 8 {
		t.Errorf("TaskID string should be 8 hex characters, got %d: %s", len(str), str)
	}
}

func TestTaskMethod_String(t *testing.T) {
	tests := []struct {
		method   TaskMethod
		expected string
	}{
		{GetObjectTaskMethod, "sui_getObject"},
		{MultiGetObjectsTaskMethod, "sui_multiGetObjects"},
		{GetObjectsByTypeTaskMethod, "sui_getObjectsByType"},
		{GetOwnedObjectsTaskMethod, "sui_getOwnedObjects"},
		{GetCheckpointTaskMethod, "sui_getCheckpoint"},
		{GetEventsTaskMethod, "sui_getEvents"},
		{UnknownTaskMethod, "UNKNOWN"},
		{TaskMethod(99), "UNKNOWN"},
	}

	for _, tt := range tests {
		result := tt.method.String()
		if result != tt.expected {
			t.Errorf("TaskMethod(%d).String() = %s, want %s", tt.method, result, tt.expected)
		}
	}
}

func TestNewTask(t *testing.T) {
	objects := []string{"0xa2b3c4d5", "0xf1e2d3c4"}
	opts := &SuiRPCOpts{
		DataOptions: DefaultSuiObjectDataOptions(),
		Async:       true,
	}

	task := NewTask(GetObjectTaskMethod, objects, opts)

	if task.ID == [4]byte{} {
		t.Error("Task should have a valid ID")
	}
	if task.Method != GetObjectTaskMethod {
		t.Errorf("Task method = %d, want %d", task.Method, GetObjectTaskMethod)
	}
	if len(task.Objects) != 2 {
		t.Errorf("Task objects count = %d, want 2", len(task.Objects))
	}
	if task.Opts != opts {
		t.Error("Task opts should match provided opts")
	}
	if task.StartTime.IsZero() {
		t.Error("Task should have a start time")
	}
	if task.taskStatus.outCh == nil {
		t.Error("Task should have outCh initialized")
	}
	if task.taskStatus.errCh == nil {
		t.Error("Task should have errCh initialized")
	}
	if task.taskStatus.doneCh == nil {
		t.Error("Task should have doneCh initialized")
	}
}

func TestTask_ObjectsHexPrefix(t *testing.T) {
	tests := []struct {
		name     string
		objects  []string
		expected []string
	}{
		{
			name:     "Single object",
			objects:  []string{"0xa2b3c4d5"},
			expected: []string{"a2"},
		},
		{
			name:     "Multiple objects same prefix",
			objects:  []string{"0xa2b3c4d5", "0xa2ffffff"},
			expected: []string{"a2"},
		},
		{
			name:     "Multiple objects different prefixes",
			objects:  []string{"0xa2b3c4d5", "0xf1e2d3c4", "0x12345678"},
			expected: []string{"a2", "f1", "12"},
		},
		{
			name:     "Mixed case",
			objects:  []string{"0xA2B3C4D5", "0xF1E2D3C4"},
			expected: []string{"A2", "F1"},
		},
		{
			name:     "Invalid short object ID",
			objects:  []string{"0xa2"},
			expected: []string{},
		},
		{
			name:     "Empty list",
			objects:  []string{},
			expected: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := NewTask(GetObjectTaskMethod, tt.objects, nil)
			result := task.ObjectsHexPrefix()

			if len(result) != len(tt.expected) {
				t.Errorf("ObjectsHexPrefix() count = %d, want %d", len(result), len(tt.expected))
				return
			}

			resultMap := make(map[string]bool)
			for _, p := range result {
				resultMap[p] = true
			}

			for _, exp := range tt.expected {
				if !resultMap[exp] {
					t.Errorf("ObjectsHexPrefix() missing prefix %s", exp)
				}
			}
		})
	}
}

func TestTask_Lifecycle(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)

	if task.Done() {
		t.Error("New task should not be done")
	}

	task.SetDone()

	if !task.Done() {
		t.Error("Task should be done after SetDone()")
	}

	task.CloseTask()

	select {
	case <-task.DoneCh():
	default:
		t.Error("DoneCh should be closed after CloseTask()")
	}

	task.CloseTask()
}

func TestTask_Results(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)
	testData := []byte(`{"result":"test"}`)

	go func() {
		task.QueueResult(testData)
	}()

	select {
	case data := <-task.Results():
		if string(data) != string(testData) {
			t.Errorf("Results() = %s, want %s", string(data), string(testData))
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("Results channel should receive data")
	}
}

func TestTask_Results_AfterClose(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)

	task.QueueResult([]byte(`{"result":"test1"}`))
	task.QueueResult([]byte(`{"result":"test2"}`))

	task.CloseTask()

	data1 := <-task.Results()
	if string(data1) != `{"result":"test1"}` {
		t.Errorf("Expected test1, got: %s", string(data1))
	}

	data2 := <-task.Results()
	if string(data2) != `{"result":"test2"}` {
		t.Errorf("Expected test2, got: %s", string(data2))
	}

	select {
	case <-task.DoneCh():
	case <-time.After(50 * time.Millisecond):
		t.Error("DoneCh should be closed after CloseTask")
	}
}

func TestTask_NodeTracking(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)

	task.SetExpectedNodeResponseCount(3)
	task.InitNodesCounter(3)

	if task.Count() != 0 {
		t.Errorf("Initial count should be 0, got %d", task.Count())
	}
	if task.Total() != 0 {
		t.Errorf("Initial total should be 0, got %d", task.Total())
	}

	task.AddTrack(0, 100)
	if task.Total() != 100 {
		t.Errorf("Total after AddTrack should be 100, got %d", task.Total())
	}
	if task.Count() != 1 {
		t.Errorf("Count after AddTrack should be 1, got %d", task.Count())
	}

	task.AddTrack(1, 200)
	if task.Total() != 300 {
		t.Errorf("Total after second AddTrack should be 300, got %d", task.Total())
	}
	if task.Count() != 2 {
		t.Errorf("Count after second AddTrack should be 2, got %d", task.Count())
	}

	task.AddTrack(0, 50)
	if task.Total() != 300 {
		t.Errorf("Total should stay 300 after duplicate nodeID, got %d", task.Total())
	}
	if task.Count() != 3 {
		t.Errorf("Count should increment to 3, got %d", task.Count())
	}
}

func TestTask_IsDone(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)

	task.SetExpectedNodeResponseCount(2)
	task.InitNodesCounter(2)

	if task.IsDone(2) {
		t.Error("Task should not be done initially")
	}

	task.AddTrack(0, 100)
	task.AddTrack(1, 100)

	if task.IsDone(2) {
		t.Error("Task should not be done with only 2 received messages")
	}

	for i := 0; i < 198; i++ {
		task.taskStatus.totalReceivedCount.Add(1)
	}

	if !task.IsDone(2) {
		t.Error("Task should be done after receiving all messages")
	}
}

func TestTask_CheckCounts(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)

	task.taskStatus.totalExpectedCount.Store(100)
	task.taskStatus.totalReceivedCount.Store(50)

	if task.CheckCounts() {
		t.Error("CheckCounts should return false when received < expected")
	}

	task.taskStatus.totalReceivedCount.Store(100)

	if !task.CheckCounts() {
		t.Error("CheckCounts should return true when received >= expected")
	}

	task.taskStatus.totalReceivedCount.Store(150)

	if !task.CheckCounts() {
		t.Error("CheckCounts should return true when received > expected")
	}
}

func TestTask_ReduceTotalExpected(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)
	task.taskStatus.totalExpectedCount.Store(100)
	task.taskStatus.totalReceivedCount.Store(10)

	task.ReduceTotalExpected(0, 20)

	if task.Total() != 80 {
		t.Errorf("Total should be 80 after reduction, got %d", task.Total())
	}
	if task.Count() != 11 {
		t.Errorf("Count should be 11 after reduction, got %d", task.Count())
	}
}

func TestTask_ResetCounter(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)
	task.InitNodesCounter(2)
	task.AddTrack(0, 100)

	initialTotal := task.Total()
	initialCount := task.Count()

	task.ResetCounter(0)

	if task.Total() != initialTotal-100+1 {
		t.Errorf("Total after reset should be %d, got %d", initialTotal-100+1, task.Total())
	}
	if task.Count() != initialCount+1 {
		t.Errorf("Count should increment after reset, got %d", task.Count())
	}
}

func TestTask_ConcurrentAccess(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)
	task.SetExpectedNodeResponseCount(10)
	task.InitNodesCounter(10)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(nodeID uint8) {
			defer wg.Done()
			task.AddTrack(nodeID, 100)
		}(uint8(i))
	}

	wg.Wait()

	if task.Total() != 1000 {
		t.Errorf("Total should be 1000 after concurrent AddTrack, got %d", task.Total())
	}
}

func TestTask_EncodeDecode(t *testing.T) {
	original := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5", "0xf1e2d3c4"}, &SuiRPCOpts{
		DataOptions: FullSuiObjectDataOptions(),
		Async:       true,
	})

	encoded, err := original.Encode()
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	decoded := &Task{}
	if err := decoded.Decode(encoded); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}

	if decoded.ID != original.ID {
		t.Error("Decoded ID should match original")
	}
	if decoded.Method != original.Method {
		t.Error("Decoded Method should match original")
	}
	if len(decoded.Objects) != len(original.Objects) {
		t.Error("Decoded Objects count should match original")
	}
}

func TestTask_GetMethods_NilOpts(t *testing.T) {
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)

	dataOpts := task.GetDataOptions()
	if dataOpts == nil {
		t.Error("GetDataOptions should return default options when nil")
	}

	filter := task.GetFilter()
	if filter != nil {
		t.Error("GetFilter should return nil when not set")
	}

	page := task.GetPage()
	if page == nil {
		t.Error("GetPage should return default page when nil")
	}
	if page.Limit != DefaultPageLimit {
		t.Errorf("Default page limit should be %d, got %d", DefaultPageLimit, page.Limit)
	}

	if task.IsAsync() {
		t.Error("IsAsync should return false when opts is nil")
	}
}

func TestTask_CreatedAt(t *testing.T) {
	before := time.Now()
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, nil)
	after := time.Now()

	createdAt := task.CreatedAt()
	if createdAt.Before(before) || createdAt.After(after) {
		t.Error("CreatedAt should be between before and after timestamps")
	}
}

func TestSuiRPCOpts_Nil(t *testing.T) {
	var opts *SuiRPCOpts
	task := NewTask(GetObjectTaskMethod, []string{"0xa2b3c4d5"}, opts)

	if task.GetDataOptions() == nil {
		t.Error("Should return default data options when opts is nil")
	}
}
