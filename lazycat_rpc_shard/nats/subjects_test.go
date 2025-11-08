package nats

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewSubjectRouter(t *testing.T) {
	router := NewSubjectRouter()
	assert.NotNil(t, router)
	assert.Equal(t, 256, len(router.prefixToSubject))
}

func TestGetObjectSubject(t *testing.T) {
	router := NewSubjectRouter()

	tests := []struct {
		name      string
		hexPrefix string
		want      string
	}{
		{
			name:      "prefix 00",
			hexPrefix: "00",
			want:      "sui.objects.00",
		},
		{
			name:      "prefix 8f",
			hexPrefix: "8f",
			want:      "sui.objects.8f",
		},
		{
			name:      "prefix ff",
			hexPrefix: "ff",
			want:      "sui.objects.ff",
		},
		{
			name:      "prefix a2",
			hexPrefix: "a2",
			want:      "sui.objects.a2",
		},
		{
			name:      "invalid prefix (fallback)",
			hexPrefix: "gg",
			want:      "sui.objects.gg",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := router.GetObjectSubject(tt.hexPrefix)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGetAllObjectSubjects(t *testing.T) {
	router := NewSubjectRouter()
	subjects := router.GetAllObjectSubjects()

	assert.Equal(t, 256, len(subjects))
	assert.Equal(t, "sui.objects.00", subjects[0])
	assert.Equal(t, "sui.objects.ff", subjects[255])

	seen := make(map[string]bool)
	for _, subject := range subjects {
		assert.False(t, seen[subject], "duplicate subject: %s", subject)
		seen[subject] = true
	}
}

func TestGetObjectSubjectsForRange(t *testing.T) {
	router := NewSubjectRouter()

	tests := []struct {
		name        string
		startPrefix string
		endPrefix   string
		wantCount   int
		wantFirst   string
		wantLast    string
		wantError   bool
	}{
		{
			name:        "Node 1 range: 00-33",
			startPrefix: "00",
			endPrefix:   "33",
			wantCount:   52,
			wantFirst:   "sui.objects.00",
			wantLast:    "sui.objects.33",
			wantError:   false,
		},
		{
			name:        "Node 2 range: 34-66",
			startPrefix: "34",
			endPrefix:   "66",
			wantCount:   51,
			wantFirst:   "sui.objects.34",
			wantLast:    "sui.objects.66",
			wantError:   false,
		},
		{
			name:        "Node 3 range: 67-99",
			startPrefix: "67",
			endPrefix:   "99",
			wantCount:   51,
			wantFirst:   "sui.objects.67",
			wantLast:    "sui.objects.99",
			wantError:   false,
		},
		{
			name:        "Node 4 range: 9a-cc",
			startPrefix: "9a",
			endPrefix:   "cc",
			wantCount:   51,
			wantFirst:   "sui.objects.9a",
			wantLast:    "sui.objects.cc",
			wantError:   false,
		},
		{
			name:        "Node 5 range: cd-ff",
			startPrefix: "cd",
			endPrefix:   "ff",
			wantCount:   51,
			wantFirst:   "sui.objects.cd",
			wantLast:    "sui.objects.ff",
			wantError:   false,
		},
		{
			name:        "single prefix",
			startPrefix: "8f",
			endPrefix:   "8f",
			wantCount:   1,
			wantFirst:   "sui.objects.8f",
			wantLast:    "sui.objects.8f",
			wantError:   false,
		},
		{
			name:        "full range",
			startPrefix: "00",
			endPrefix:   "ff",
			wantCount:   256,
			wantFirst:   "sui.objects.00",
			wantLast:    "sui.objects.ff",
			wantError:   false,
		},
		{
			name:        "invalid range - start > end",
			startPrefix: "ff",
			endPrefix:   "00",
			wantError:   true,
		},
		{
			name:        "invalid hex prefix",
			startPrefix: "gg",
			endPrefix:   "ff",
			wantError:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subjects, err := router.GetObjectSubjectsForRange(tt.startPrefix, tt.endPrefix)

			if tt.wantError {
				assert.Error(t, err)
				return
			}

			assert.NoError(t, err)
			assert.Equal(t, tt.wantCount, len(subjects))
			if tt.wantCount > 0 {
				assert.Equal(t, tt.wantFirst, subjects[0])
				assert.Equal(t, tt.wantLast, subjects[len(subjects)-1])
			}
		})
	}
}

func TestVerifyNodeRanges(t *testing.T) {
	router := NewSubjectRouter()

	node1, _ := router.GetObjectSubjectsForRange("00", "33")
	node2, _ := router.GetObjectSubjectsForRange("34", "66")
	node3, _ := router.GetObjectSubjectsForRange("67", "99")
	node4, _ := router.GetObjectSubjectsForRange("9a", "cc")
	node5, _ := router.GetObjectSubjectsForRange("cd", "ff")

	totalSubjects := len(node1) + len(node2) + len(node3) + len(node4) + len(node5)
	assert.Equal(t, 256, totalSubjects, "all 256 prefixes should be covered")

	subjectMap := make(map[string]bool)
	for _, subjects := range [][]string{node1, node2, node3, node4, node5} {
		for _, subject := range subjects {
			assert.False(t, subjectMap[subject], "duplicate subject across nodes: %s", subject)
			subjectMap[subject] = true
		}
	}

	t.Logf("Node 1: %d subjects", len(node1))
	t.Logf("Node 2: %d subjects", len(node2))
	t.Logf("Node 3: %d subjects", len(node3))
	t.Logf("Node 4: %d subjects", len(node4))
	t.Logf("Node 5: %d subjects", len(node5))
}

func TestGetTransactionSubject(t *testing.T) {
	subject := GetTransactionSubject()
	assert.Equal(t, "sui.transactions.*", subject)
}

func TestGetCheckpointSubject(t *testing.T) {
	subject := GetCheckpointSubject()
	assert.Equal(t, "sui.checkpoints.*", subject)
}

func TestGetEventSubject(t *testing.T) {
	tests := []struct {
		name      string
		eventType string
		want      string
	}{
		{
			name:      "all events",
			eventType: "",
			want:      "sui.events.*",
		},
		{
			name:      "specific event type",
			eventType: "MoveEvent",
			want:      "sui.events.MoveEvent",
		},
		{
			name:      "coin event",
			eventType: "0x2::coin::CoinCreated",
			want:      "sui.events.0x2::coin::CoinCreated",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GetEventSubject(tt.eventType)
			assert.Equal(t, tt.want, got)
		})
	}
}

func BenchmarkGetObjectSubject(b *testing.B) {
	router := NewSubjectRouter()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = router.GetObjectSubject("8f")
	}
}

func BenchmarkGetAllObjectSubjects(b *testing.B) {
	router := NewSubjectRouter()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = router.GetAllObjectSubjects()
	}
}

func BenchmarkGetObjectSubjectsForRange(b *testing.B) {
	router := NewSubjectRouter()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = router.GetObjectSubjectsForRange("00", "33")
	}
}
