package constants

// TaskStatus represents the status of a task.
type TaskStatus string

const (
	TaskStatusStarted TaskStatus = "STARTED"

	// MaxAgeJetStream defines the maximum age for messages in JetStream (in seconds).
	MaxAgeJetStream = 86400
)

// NatsTask represents a task message in the NATS system.
type NatsTask struct {
	TaskID  string `json:"task_id"`
	Status  string `json:"status"`
	Payload any    `json:"payload,omitempty"`
}
