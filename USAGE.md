# Integration Guide

This guide shows how to integrate go-tasks-worker into your existing Go project.

## Installation

### Option 1: GitHub Module (Recommended)

Add to your `go.mod`:

```bash
go get github.com/praneethtkonda/go-tasks-worker@latest
```

Or manually edit `go.mod`:

```
require github.com/praneethtkonda/go-tasks-worker v1.0.0
```

Then download:

```bash
go mod tidy
```

### Option 2: Local Development

Clone and reference locally:

```bash
go mod edit -replace github.com/praneethtkonda/go-tasks-worker=../go-tasks-worker
go mod tidy
```

## Basic Setup

### 1. Initialize NATS Connection

```go
import "github.com/praneethtkonda/go-tasks-worker/util"

func main() {
	tasker, err := util.NewTasker(
		"nats://localhost:4222",
		"my-stream",
		"my-kv",
	)
	if err != nil {
		log.Fatal(err)
	}
	defer tasker.Stop()

	tasker.Start()
	// ... rest of your code
}
```

### 2. Create Tasks

```go
import "github.com/praneethtkonda/go-tasks-worker/constants"

task := &constants.NatsTask{
	Status: "PENDING",
	Payload: map[string]interface{}{
		"user_id": 123,
		"action": "process_order",
	},
}

taskID, err := tasker.CreateTask("orders.new", task)
if err != nil {
	return err
}
```

### 3. Process Tasks

```go
import "github.com/nats-io/nats.go/jetstream"

err := tasker.Register(
	[]string{"orders.new"},
	"order-workers",
	func(t *util.Tasker, msg jetstream.Msg) {
		// Process task
		var task constants.NatsTask
		json.Unmarshal(msg.Data(), &task)
		
		// Do work...
		
		// Update status
		task.Status = "COMPLETED"
		t.UpdateTask(task.TaskID, task)
	},
)
```

## Configuration

### Environment Variables

Create `.env` in your project:

```bash
NATS_URL=nats://localhost:4222
TASKS_STREAM=my-tasks
TASKS_KV_BUCKET=my-kv
MAX_WORKERS=5
BATCH_SIZE=10
```

Load in your code:

```go
import "os"

natsURL := os.Getenv("NATS_URL")
if natsURL == "" {
	natsURL = "nats://localhost:4222"
}

tasker, _ := util.NewTasker(natsURL, "my-stream", "my-kv")
```

### From Config File

Use a configuration package:

```go
type Config struct {
	NATS struct {
		URL string `toml:"url"`
		Port int `toml:"port"`
	} `toml:"nats"`
	Tasks struct {
		Stream string `toml:"stream"`
		KV string `toml:"kv_bucket"`
	} `toml:"tasks"`
}

// Load config from TOML/YAML/JSON file
// Then use:
tasker, _ := util.NewTasker(cfg.NATS.URL, cfg.Tasks.Stream, cfg.Tasks.KV)
```

## Common Patterns

### Pattern 1: Simple Event Handling

```go
// Anywhere in your code
func handleUserSignup(userID int) error {
	task := &constants.NatsTask{
		Payload: map[string]interface{}{
			"user_id": userID,
			"action": "send_welcome_email",
		},
	}
	
	_, err := tasker.CreateTask("user.signup", task)
	return err
}

// Elsewhere: consumer
tasker.Register(
	[]string{"user.signup"},
	"signup-handlers",
	handleSignupTask,
)
```

### Pattern 2: Multi-Stage Pipeline

```go
// Stage 1: Validate
tasker.Register([]string{"order.new"}, "validators", func(t *util.Tasker, msg jetstream.Msg) {
	// Validate...
	task.Status = "VALIDATED"
	t.CreateTask("order.payment", task)  // Move to next stage
})

// Stage 2: Process payment
tasker.Register([]string{"order.payment"}, "payment-processors", func(t *util.Tasker, msg jetstream.Msg) {
	// Process payment...
	task.Status = "PAID"
	t.CreateTask("order.fulfillment", task)  // Move to next stage
})

// Stage 3: Fulfill
tasker.Register([]string{"order.fulfillment"}, "fulfillment-workers", func(t *util.Tasker, msg jetstream.Msg) {
	// Fulfill...
	task.Status = "SHIPPED"
	t.UpdateTask(task.TaskID, task)
})
```

### Pattern 3: Request-Response Simulation

```go
// Create task and store task ID
taskID, _ := tasker.CreateTask("compute.request", task)

// Poll for result
for i := 0; i < 30; i++ {
	result, _ := tasker.GetTask(taskID)
	if result != "" {
		var storedTask constants.NatsTask
		json.Unmarshal([]byte(result), &storedTask)
		if storedTask.Status == "COMPLETED" {
			return storedTask
		}
	}
	time.Sleep(1 * time.Second)
}
```

### Pattern 4: Batch Processing

```go
// Create many tasks
taskIDs := []string{}
for _, item := range largeDataset {
	task := &constants.NatsTask{
		Payload: item,
	}
	id, _ := tasker.CreateTask("batch.process", task)
	taskIDs = append(taskIDs, id)
}

// Process with worker pool
tasker.RegisterForever(
	[]string{"batch.process"},
	"batch-workers",
	10,    // 10 concurrent workers
	50,    // process 50 at a time
	processBatchItem,
)

// Monitor completion
completed := 0
for completed < len(taskIDs) {
	for _, id := range taskIDs {
		result, _ := tasker.GetTask(id)
		if result != "" {
			completed++
		}
	}
	time.Sleep(100 * time.Millisecond)
}
```

## Error Handling

### Handle Connection Errors

```go
tasker, err := util.NewTasker(natsURL, stream, kv)
if err != nil {
	if strings.Contains(err.Error(), "connection refused") {
		log.Fatal("NATS server not running")
	}
	log.Fatal(err)
}
```

### Handle Task Errors

```go
taskID, err := tasker.CreateTask("my.subject", task)
if err != nil {
	if strings.Contains(err.Error(), "failed to publish") {
		// Retry logic
		return retry(func() error {
			_, err := tasker.CreateTask("my.subject", task)
			return err
		})
	}
	return err
}
```

### Handle Processing Errors

```go
err = tasker.Register(subjects, group, func(t *util.Tasker, msg jetstream.Msg) {
	var task constants.NatsTask
	if err := json.Unmarshal(msg.Data(), &task); err != nil {
		slog.Error("unmarshal error", slog.String("error", err.Error()))
		return  // Don't ack, message will be retried
	}
	
	if err := processTask(task); err != nil {
		task.Status = "FAILED"
		task.Payload = map[string]interface{}{
			"error": err.Error(),
		}
		t.UpdateTask(task.TaskID, task)
		return
	}
	
	task.Status = "COMPLETED"
	t.UpdateTask(task.TaskID, task)
})
```

## Testing

### Unit Testing with Mock Tasker

```go
type MockTasker struct {
	CreatedTasks map[string]*constants.NatsTask
	UpdatedTasks map[string]*constants.NatsTask
}

func (m *MockTasker) CreateTask(subject string, task *constants.NatsTask) (string, error) {
	id := uuid.New().String()
	m.CreatedTasks[id] = task
	return id, nil
}

func (m *MockTasker) UpdateTask(id string, task constants.NatsTask) error {
	m.UpdatedTasks[id] = &task
	return nil
}

// In your test
func TestCreateOrder(t *testing.T) {
	mock := &MockTasker{
		CreatedTasks: make(map[string]*constants.NatsTask),
	}
	
	// Test your order creation logic
	createOrder(mock, orderData)
	
	// Verify task was created
	if len(mock.CreatedTasks) != 1 {
		t.Fatal("expected 1 task created")
	}
}
```

### Integration Testing

```go
func TestWithRealNATS(t *testing.T) {
	// Start NATS for testing
	tasker, err := util.NewTasker("nats://localhost:4222", "test-stream", "test-kv")
	if err != nil {
		t.Skip("NATS not available")
	}
	defer tasker.Stop()
	
	// Run your tests
	taskID, _ := tasker.CreateTask("test.subject", task)
	
	// Verify state
	result, _ := tasker.GetTask(taskID)
	if result == "" {
		t.Fatal("task not found")
	}
}
```

## Performance Tuning

### Optimize Worker Pool Size

```go
import "runtime"

// Start with CPU count
numWorkers := runtime.NumCPU()

// For I/O-bound tasks, use more workers
if ioHeavy {
	numWorkers = runtime.NumCPU() * 2
}

tasker.RegisterForever(subjects, group, numWorkers, batchSize, callback)
```

### Optimize Batch Size

- **Small batches** (5-10): Lower latency, more overhead
- **Medium batches** (10-30): Balanced
- **Large batches** (50+): High throughput, higher latency

Choose based on your message size and processing time.

### Monitor Performance

```go
import "time"

start := time.Now()
taskID, _ := tasker.CreateTask("my.subject", task)
slog.Info("task created", slog.Duration("latency", time.Since(start)))

// Monitor in callback
before := time.Now()
processTask(task)
slog.Info("task processed", slog.Duration("processing_time", time.Since(before)))
```

## Deployment

### Docker Deployment

1. Build your image
2. Reference NATS via environment:

```dockerfile
FROM golang:1.25

WORKDIR /app
COPY . .

RUN go build -o myapp .

ENV NATS_URL=nats://nats:4222
CMD ["./myapp"]
```

3. Use docker-compose:

```yaml
services:
  nats:
    image: nats:latest
    ports:
      - "4222:4222"
  
  myapp:
    build: .
    environment:
      - NATS_URL=nats://nats:4222
    depends_on:
      nats:
        condition: service_healthy
```

### Kubernetes Deployment

Use Helm chart or manifests:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
data:
  NATS_URL: "nats://nats-server.default.svc.cluster.local:4222"
  TASKS_STREAM: "my-tasks"
```

Then reference in pod spec:

```yaml
env:
  - name: NATS_URL
    valueFrom:
      configMapKeyRef:
        name: app-config
        key: NATS_URL
```

## Troubleshooting

### "Cannot import package"

Verify import path matches your module name:

```go
	import "github.com/praneethtkonda/go-tasks-worker/util"
	import "github.com/praneethtkonda/go-tasks-worker/constants"
```

### "Connection refused"

Ensure NATS is running:

```bash
# Check if running locally
curl http://localhost:8222/varz

# Or with docker-compose
docker-compose ps
```

### "Stream not found"

NATS creates streams automatically. If issues persist:

```bash
# Check streams
nats stream list

# Recreate stream
nats stream rm my-stream
# Then connect app and recreate
```

## Next Steps

- Review [examples/](../examples/) for complete patterns
- Read [DOCKER.md](./DOCKER.md) for containerization
- Check [API.md](./API.md) for detailed API docs
