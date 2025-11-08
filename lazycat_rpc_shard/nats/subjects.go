package nats

import "fmt"

const (
	StreamNameObjects      = "SUI_OBJECTS"
	StreamNameTransactions = "SUI_TRANSACTIONS"
	StreamNameCheckpoints  = "SUI_CHECKPOINTS"
	StreamNameEvents       = "SUI_EVENTS"

	SubjectPrefixObjects      = "sui.objects"
	SubjectPrefixTransactions = "sui.transactions"
	SubjectPrefixCheckpoints  = "sui.checkpoints"
	SubjectPrefixEvents       = "sui.events"
)

type SubjectRouter struct {
	prefixToSubject map[string]string
}

func NewSubjectRouter() *SubjectRouter {
	router := &SubjectRouter{
		prefixToSubject: make(map[string]string, 256),
	}

	for i := 0; i < 256; i++ {
		prefix := fmt.Sprintf("%02x", i)
		subject := fmt.Sprintf("%s.%s", SubjectPrefixObjects, prefix)
		router.prefixToSubject[prefix] = subject
	}

	return router
}

func (r *SubjectRouter) GetObjectSubject(hexPrefix string) string {
	if subject, exists := r.prefixToSubject[hexPrefix]; exists {
		return subject
	}
	return fmt.Sprintf("%s.%s", SubjectPrefixObjects, hexPrefix)
}

func (r *SubjectRouter) GetAllObjectSubjects() []string {
	subjects := make([]string, 0, 256)
	for i := 0; i < 256; i++ {
		prefix := fmt.Sprintf("%02x", i)
		subjects = append(subjects, r.GetObjectSubject(prefix))
	}
	return subjects
}

func (r *SubjectRouter) GetObjectSubjectsForRange(startPrefix, endPrefix string) ([]string, error) {
	start := hexToInt(startPrefix)
	end := hexToInt(endPrefix)

	if start < 0 || end < 0 || start > 255 || end > 255 {
		return nil, fmt.Errorf("invalid hex range: %s to %s", startPrefix, endPrefix)
	}

	if start > end {
		return nil, fmt.Errorf("start prefix (%s) must be <= end prefix (%s)", startPrefix, endPrefix)
	}

	subjects := make([]string, 0, end-start+1)
	for i := start; i <= end; i++ {
		prefix := fmt.Sprintf("%02x", i)
		subjects = append(subjects, r.GetObjectSubject(prefix))
	}

	return subjects, nil
}

func GetTransactionSubject() string {
	return SubjectPrefixTransactions + ".*"
}

func GetCheckpointSubject() string {
	return SubjectPrefixCheckpoints + ".*"
}

func GetEventSubject(eventType string) string {
	if eventType == "" {
		return SubjectPrefixEvents + ".*"
	}
	return fmt.Sprintf("%s.%s", SubjectPrefixEvents, eventType)
}

func hexToInt(hex string) int {
	var result int
	_, err := fmt.Sscanf(hex, "%x", &result)
	if err != nil {
		return -1
	}
	return result
}
