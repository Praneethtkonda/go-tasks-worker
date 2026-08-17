# API Reference

Complete API documentation for go-tasks-worker.

## Table of Contents

- [Types](#types)
- [Functions](#functions)
- [Error Handling](#error-handling)
- [Constants](#constants)

## Types

### `Tasker`

The main worker interface for creating and processing tasks.

```go
type Tasker struct {
	// Private fields
	conn   *nats.Conn
	js     jetstream.JetStream
	kv     jetstream.KeyValue
	stream string
}
```

#### Creating a Tasker

```go
func NewTasker(natsURL string, stream string, kvBucket string) (*Tasker, error)
```

**Parameters:**
- `natsURL` (string) — NATS server URL (e.g., `nats://localhost:4222`)
- `stream` (string) — JetStream stream name for publishing tasks
- `kvBucket` (string) — Key-value bucket name for task state storage

**Returns:**
- `(*Tasker, error)` — Tasker instance or error

**Example:**

```go
tasker, err := util.NewTasker(
	"nats://localhost:4222",
	"orders-stream",
	"orders-kv",
)
if err != nil {
	log.Fatalf("Failed to create tasker: %v", err)
}
defer tasker.Stop()
```

**Errors:**
- `"failed to connect to NATS"` — Connection failed (check NATS server URL and connectivity)
- `"failed to create JetStream context"` — JetStream initialization failed
- `"failed to create or update key-value store"` — KV bucket creation failed

### `NatsTask`

Represents a single task in the system.

```go
type NatsTask struct {
	TaskID  string `json:"task_id"`      // Unique task ID (auto-generated)
	Status  string `json:"status"`       // Task status (e.g., "STARTED", "COMPLETED")
	Payload any    `json:"payload,omitempty"` // Custom task data (any JSON-serializable type)
}
```

**Fields:**
- `TaskID` — Unique identifier, auto-generated when task is created
- `Status` — Current task status (you define the values)
- `Payload` — Custom data for your task (must be JSON-serializable)

**Example:**

```go
task := &constants.NatsTask{
	// TaskID will be auto-generated
	Status: "PENDING",
	Payload: map[string]interface{}{
		"order_id": 12345,
		"customer": "john@example.com",
		"items": []string{"item1", "item2"},
		"total": 99.99,
	},
}

taskID, err := tasker.CreateTask("orders.process", task)
// taskID will be something like: "550e8400-e29b-41d4-a716-446655440000"
// task.TaskID is now set to taskID
```

## Functions

### `Start()`

Initializes the Tasker and logs startup message.

```go
func (t *Tasker) Start()
```

**Returns:** `void`

**Example:**

```go
tasker.Start()
// Output: INFO NATS Tasker utility is running
```

### `Stop()`

Gracefully stops the Tasker, drains connections, and closes all resources.

```go
func (t *Tasker) Stop()
```

**Returns:** `void`

**Important:** Always defer this to ensure cleanup:

```go
tasker, _ := util.NewTasker(url, stream, kv)
defer tasker.Stop()
```

### `CreateTask(subject, task)`

Creates a new task and publishes it to a subject.

```go
func (t *Tasker) CreateTask(subject string, task *constants.NatsTask) (string, error)
```

**Parameters:**
- `subject` (string) — NATS subject for routing (e.g., `orders.process`, `emails.send`)
- `task` (*NatsTask) — Task object with payload

**Returns:**
- `(string, error)` — Task ID (UUID format) or error

**Example:**

```go
task := &constants.NatsTask{
	Status: "PENDING",
	Payload: map[string]interface{}{
		"email": "user@example.com",
		"template": "welcome",
	},
}

taskID, err := tasker.CreateTask("emails.send", task)
if err != nil {
	return fmt.Errorf("failed to create task: %w", err)
}

fmt.Println("Task created:", taskID)
// Output: Task created: 550e8400-e29b-41d4-a716-446655440000
```

**Errors:**
- `"failed to marshal task to JSON"` — Task cannot be serialized to JSON
- `"failed to store task in key-value store"` — KV storage failed
- `"failed to publish task to message store"` — JetStream publish failed

**Notes:**
- Task ID is auto-generated and assigned to `task.TaskID`
- Task is stored in KV for persistence
- Task is published to subject for consumers to process
- Multiple consumers can listen to the same subject

### `Register(subjects, deliverGroup, callback)`

Subscribes to task messages and processes them with a single consumer (blocking).

```go
func (t *Tasker) Register(
	subjects []string,
	deliverGroup string,
	fn func(*Tasker, jetstream.Msg),
) error
```

**Parameters:**
- `subjects` ([]string) — Array of subjects to listen to
- `deliverGroup` (string) — Consumer group name for acknowledgment tracking
- `fn` (callback) — Function invoked for each message

**Returns:**
- `error` — Error or nil if successful

**Example:**

```go
err := tasker.Register(
	[]string{"emails.send", "emails.notify"},
	"email-handlers",
	func(t *util.Tasker, msg jetstream.Msg) {
		var task constants.NatsTask
		json.Unmarshal(msg.Data(), &task)
		
		fmt.Printf("Processing task: %s\n", task.TaskID)
		
		// Do work...
		time.Sleep(1 * time.Second)
		
		// Update status
		task.Status = "SENT"
		t.UpdateTask(task.TaskID, task)
	},
)

if err != nil {
	log.Fatal(err)
}
```

**Errors:**
- `"invalid Tasker or callback function"` — Tasker or callback is nil
- `"failed to get consumer"` — Consumer creation failed
- `"failed to consume messages"` — Message consumption failed

**Notes:**
- This call blocks indefinitely
- Messages are processed sequentially
- Callback has 2-minute timeout (can cause timeouts if processing takes longer)
- For parallel processing, use `RegisterForever` instead

### `RegisterForever(subjects, deliverGroup, maxWorkers, maxBatchSize, callback)`

Subscribes to task messages and spawns multiple workers for parallel processing.

```go
func (t *Tasker) RegisterForever(
	subjects []string,
	deliverGroup string,
	maxWorkers int,
	maxBatchSize int,
	fn func(*Tasker, jetstream.Msg),
)
```

**Parameters:**
- `subjects` ([]string) — Array of subjects to listen to
- `deliverGroup` (string) — Consumer group name
- `maxWorkers` (int) — Number of concurrent worker goroutines
- `maxBatchSize` (int) — Number of messages to fetch per batch
- `fn` (callback) — Worker callback function

**Returns:** `void` (blocking call)

**Example:**

```go
tasker.RegisterForever(
	[]string{"orders.process"},
	"order-workers",
	5,    // maxWorkers: 5 concurrent workers
	20,   // maxBatchSize: fetch 20 messages at a time
	func(t *util.Tasker, msg jetstream.Msg) {
		var task constants.NatsTask
		json.Unmarshal(msg.Data(), &task)
		
		// Each worker processes its own message in parallel
		processOrder(task)
		
		task.Status = "COMPLETED"
		t.UpdateTask(task.TaskID, task)
	},
)

// This call blocks indefinitely (or until workers stop via signal)
```

**Worker Behavior:**
- Each worker fetches `maxBatchSize` messages
- All workers process messages in parallel
- Each worker handles OS signals (Ctrl+C, SIGTERM) for graceful shutdown
- Unacked messages are retried

**Example with Resource Monitoring:**

```go
import "runtime"

// Use CPU count + 1 for I/O-bound tasks
workers := runtime.NumCPU() + 1

tasker.RegisterForever(subjects, group, workers, 10, processTask)
```

**Notes:**
- Blocks until SIGTERM or Ctrl+C is received
- No validation on maxWorkers or maxBatchSize (use reasonable values: 1-20 for workers, 5-100 for batch size)
- Each worker independently handles the graceful shutdown signal

### `UpdateTask(taskID, modifiedTask)`

Updates an existing task in the KV store.

```go
func (t *Tasker) UpdateTask(taskID string, modifiedPayload constants.NatsTask) error
```

**Parameters:**
- `taskID` (string) — Task ID to update (usually from `task.TaskID`)
- `modifiedPayload` (NatsTask) — Updated task object

**Returns:**
- `error` — Error or nil if successful

**Example:**

```go
// Retrieve task
storedData, err := tasker.GetTask(taskID)
var task constants.NatsTask
json.Unmarshal([]byte(storedData), &task)

// Modify
task.Status = "COMPLETED"
task.Payload = map[string]interface{}{
	"result": "processed successfully",
	"timestamp": time.Now(),
}

// Update
err := tasker.UpdateTask(taskID, task)
if err != nil {
	log.Printf("Failed to update task: %v", err)
}
```

**Errors:**
- `"failed to marshal task payload to JSON"` — Task cannot be serialized
- `"failed to update task in key-value store"` — KV update failed

**Notes:**
- Updates the full task object (not a partial update)
- Previous version is overwritten
- Update is synchronous (blocks until written)

### `GetTask(taskID)`

Retrieves a task's current state from the KV store.

```go
func (t *Tasker) GetTask(taskID string) (string, error)
```

**Parameters:**
- `taskID` (string) — Task ID to retrieve

**Returns:**
- `(string, error)` — JSON task data or error

**Example:**

```go
jsonData, err := tasker.GetTask(taskID)
if err != nil {
	log.Printf("Failed to retrieve task: %v", err)
	return
}

// Parse JSON
var task constants.NatsTask
err = json.Unmarshal([]byte(jsonData), &task)
if err != nil {
	log.Printf("Failed to parse task JSON: %v", err)
	return
}

fmt.Printf("Task status: %s\n", task.Status)
```

**Errors:**
- `"failed to retrieve task from key-value store"` — Task not found or KV error

**Returns:**
- Empty string on error (wrapped in error return value)

**Notes:**
- Returns JSON string representation of the task
- Must be unmarshaled to access fields
- Returns error if task doesn't exist

## Error Handling

### Error Types

All errors returned follow Go conventions and use error wrapping (`fmt.Errorf(...%w...)`).

```go
// Example error chain
err := tasker.CreateTask("subject", task)
if err != nil {
	// Error will be something like:
	// "failed to publish task to message store: no responders available"
	// You can check the underlying error:
	if strings.Contains(err.Error(), "no responders") {
		// Handle specific error
	}
}
```

### Common Error Patterns

```go
// Connection errors
if err := tasker.CreateTask(subject, task); err != nil {
	if strings.Contains(err.Error(), "connection") {
		// Reconnect logic
		tasker.Stop()
		tasker, _ = util.NewTasker(url, stream, kv)
	}
}

// Processing errors (don't ack message, it will be retried)
tasker.Register(subjects, group, func(t *util.Tasker, msg jetstream.Msg) {
	if err := processTask(task); err != nil {
		slog.Error("processing failed", slog.String("error", err.Error()))
		// Return without acking - NATS will retry
		return
	}
	
	// Only ack on success
	msg.Ack()
})
```

## Constants

### Task Status

```go
const (
	TaskStatusStarted TaskStatus = "STARTED"
)
```

You can define your own status values as strings.

**Common Status Values:**
- `"STARTED"` — Task just created
- `"PENDING"` — Waiting to be processed
- `"PROCESSING"` — Currently being processed
- `"COMPLETED"` — Successfully completed
- `"FAILED"` — Processing failed
- `"RETRYING"` — Waiting for retry

**Example:**

```go
type OrderStatus = string

const (
	OrderPending    = "PENDING"
	OrderProcessing = "PROCESSING"
	OrderShipped    = "SHIPPED"
	OrderFailed     = "FAILED"
)

task := &constants.NatsTask{
	Status: OrderPending,
}
```

### JetStream Configuration

```go
const (
	MaxAgeJetStream = 86400  // 24 hours in seconds
)
```

This defines how long messages are retained in the stream before being automatically deleted.

## Callback Function Signature

```go
type TaskCallback func(*Tasker, jetstream.Msg)
```

**Parameters:**
- `*Tasker` — Access to Tasker instance for UpdateTask, GetTask, CreateTask
- `jetstream.Msg` — The NATS JetStream message

**Inside Callback:**

```go
func myCallback(t *util.Tasker, msg jetstream.Msg) {
	// msg.Data() — The task JSON payload
	// msg.Ack() — Acknowledge the message
	// msg.Nak() — Negative acknowledge (for retry)
	
	var task constants.NatsTask
	json.Unmarshal(msg.Data(), &task)
	
	// Do work...
	
	// Update state
	t.UpdateTask(task.TaskID, task)
	
	// Message is auto-acknowledged after callback returns
	// (no need to call msg.Ack() manually)
}
```

## Performance Characteristics

| Operation | Latency | Notes |
|-----------|---------|-------|
| `NewTasker` | 100-500ms | Connects to NATS, creates streams/KV |
| `CreateTask` | 10-50ms | Publishes to JetStream + KV store |
| `UpdateTask` | 5-20ms | Writes to KV store |
| `GetTask` | 5-20ms | Reads from KV store |
| `Register` | <1ms (per msg) | Processes messages sequentially |
| `RegisterForever` | <1ms (per msg, multiplied by workers) | Parallel processing |

**Notes:**
- Latencies depend on NATS server location and network
- `CreateTask` is slower due to double write (JetStream + KV)
- `RegisterForever` processes `maxWorkers` messages in parallel

## Examples

See [examples/](../examples/) for complete working examples:

- [simple_producer.go](../examples/simple_producer.go) — Create tasks
- [simple_consumer.go](../examples/simple_consumer.go) — Process tasks
- [worker_pool.go](../examples/worker_pool.go) — Parallel processing
- [email_service.go](../examples/email_service.go) — Full system example
