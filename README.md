# NATS Go Tasks Worker

A lightweight, production-ready Go utility for building scalable task processing systems using NATS JetStream.

[![Go Version](https://img.shields.io/badge/go-1.25+-blue)](https://golang.org)
[![License](https://img.shields.io/badge/license-MIT-green)]()

## Features

- 🚀 **Simple API** — Easy-to-use task creation and processing
- 🔄 **Worker Pools** — Built-in support for concurrent workers
- 💾 **Persistent Storage** — KV-based task state management
- 🛑 **Graceful Shutdown** — Signal handling with proper cleanup
- ⏱️ **Timeout Management** — Automatic callback timeouts (2 minutes)
- 📝 **Structured Logging** — Modern Go `log/slog` integration (Go 1.21+)
- ✅ **Error Handling** — Proper error wrapping for debugging
- 🔌 **Plug & Play** — Drop into any Go project as a module

## Quick Start

### Installation

```bash
go get github.com/praneethtkonda/go-tasks-worker
```

Or add to your `go.mod`:

```go
require github.com/praneethtkonda/go-tasks-worker v1.0.0
```

### Basic Usage

```go
package main

import (
	"log/slog"
	"github.com/praneethtkonda/go-tasks-worker/constants"
	"github.com/praneethtkonda/go-tasks-worker/util"
)

func main() {
	// Initialize the Tasker
	tasker, err := util.NewTasker(
		"nats://localhost:4222",  // NATS URL
		"tasks-stream",           // Stream name
		"tasks-kv",              // KV bucket name
	)
	if err != nil {
		slog.Error("initialization failed", slog.String("error", err.Error()))
		return
	}
	defer tasker.Stop()

	tasker.Start()

	// Create a task
	task := &constants.NatsTask{
		Status: "PENDING",
		Payload: map[string]interface{}{
			"user_id": 123,
			"action":  "send_email",
		},
	}

	taskID, err := tasker.CreateTask("user.notifications", task)
	if err != nil {
		slog.Error("failed to create task", slog.String("error", err.Error()))
		return
	}

	slog.Info("task created", slog.String("task_id", taskID))
}
```

## Core API

### `NewTasker(natsURL, stream, kvBucket)`

Initializes a new Tasker instance.

**Parameters:**
- `natsURL` (string) — NATS server URL (e.g., `nats://localhost:4222`)
- `stream` (string) — JetStream stream name for your tasks
- `kvBucket` (string) — Key-value bucket name for task state

**Returns:**
- `(*Tasker, error)` — Tasker instance or error

```go
tasker, err := util.NewTasker("nats://localhost:4222", "my-stream", "my-kv")
if err != nil {
	return err
}
```

### `CreateTask(subject, task)`

Creates a new task and publishes it to a subject.

**Parameters:**
- `subject` (string) — NATS subject for routing (e.g., `orders.process`)
- `task` (*NatsTask) — Task object with payload

**Returns:**
- `(string, error)` — Task ID or error

```go
task := &constants.NatsTask{
	Payload: map[string]interface{}{
		"order_id": 42,
		"amount":   99.99,
	},
}

taskID, err := tasker.CreateTask("orders.process", task)
if err != nil {
	return err
}
```

### `Register(subjects, deliverGroup, callback)`

Subscribes to task messages and processes them with a single consumer.

**Parameters:**
- `subjects` ([]string) — Array of subjects to listen to
- `deliverGroup` (string) — Consumer group name for acknowledgment
- `callback` (func) — Function invoked for each message

**Returns:**
- `error` — Error or nil

```go
err := tasker.Register(
	[]string{"orders.process"},
	"order-processors",
	func(t *util.Tasker, msg jetstream.Msg) {
		// Process task
	},
)
```

### `RegisterForever(subjects, deliverGroup, maxWorkers, maxBatchSize, callback)`

Subscribes and spawns multiple workers for parallel task processing.

**Parameters:**
- `subjects` ([]string) — Array of subjects to listen to
- `deliverGroup` (string) — Consumer group name
- `maxWorkers` (int) — Number of concurrent workers
- `maxBatchSize` (int) — Messages to fetch per batch
- `callback` (func) — Worker callback function

**Returns:**
- `void` (blocks until workers stop)

```go
tasker.RegisterForever(
	[]string{"orders.process", "payments.process"},
	"heavy-workers",
	5,    // 5 concurrent workers
	10,   // fetch 10 messages at a time
	func(t *util.Tasker, msg jetstream.Msg) {
		// Worker processes task here
	},
)
```

### `UpdateTask(taskID, modifiedTask)`

Updates an existing task in the KV store.

**Parameters:**
- `taskID` (string) — Task ID to update
- `modifiedTask` (NatsTask) — Updated task object

**Returns:**
- `error` — Error or nil

```go
task.Status = "COMPLETED"
err := tasker.UpdateTask(taskID, task)
if err != nil {
	return err
}
```

### `GetTask(taskID)`

Retrieves a task's current state from the KV store.

**Parameters:**
- `taskID` (string) — Task ID to retrieve

**Returns:**
- `(string, error)` — JSON task data or error

```go
jsonData, err := tasker.GetTask(taskID)
if err != nil {
	return err
}

var task constants.NatsTask
json.Unmarshal([]byte(jsonData), &task)
```

### `Stop()`

Gracefully stops the Tasker and closes connections.

```go
defer tasker.Stop()
```

## Data Structures

### `NatsTask`

```go
type NatsTask struct {
	TaskID  string `json:"task_id"`      // Unique task ID
	Status  string `json:"status"`       // Task status (e.g., "STARTED", "COMPLETED")
	Payload any    `json:"payload,omitempty"` // Custom task data
}
```

### `TaskStatus` (Constants)

```go
const (
	TaskStatusStarted TaskStatus = "STARTED"
	MaxAgeJetStream = 86400 // 24 hours in seconds
)
```

## Module Information

- **Go Version**: 1.25.0
- **NATS Client**: v1.53.1
- **Google UUID**: v1.6.0
- **Update Frequency**: Latest stable versions

## Project Structure

```
go-tasks-worker/
├── constants/
│   └── constants.go              # Task definitions and constants
├── util/
│   └── tasker.go                 # Core Tasker implementation
├── examples/
│   ├── simple_producer.go        # Basic task creation
│   ├── simple_consumer.go        # Basic task processing
│   ├── worker_pool.go            # Multi-worker setup
│   ├── email_service.go          # Real-world email service
│   ├── order_processing.go       # Order service example
│   └── README.md                 # Example documentation
├── go.mod                        # Module definition
├── go.sum                        # Dependency checksums
├── README.md                     # This file (Getting started)
├── USAGE.md                      # Integration guide (How to import)
└── API.md                        # Detailed API documentation
```

## Quick Examples

See the [examples/](./examples/) directory for complete, runnable examples:

### Example 1: Simple Task Producer
Enqueue work for background processing.
- **File**: [examples/simple_producer.go](./examples/simple_producer.go)
- **Run**: `go run examples/simple_producer.go`

### Example 2: Simple Task Consumer
Process tasks one at a time.
- **File**: [examples/simple_consumer.go](./examples/simple_consumer.go)
- **Run**: `go run examples/simple_consumer.go`

### Example 3: Worker Pool
Process multiple tasks in parallel.
- **File**: [examples/worker_pool.go](./examples/worker_pool.go)
- **Run**: `go run examples/worker_pool.go`

### Example 4: Email Service
Complete email delivery system with state tracking.
- **File**: [examples/email_service.go](./examples/email_service.go)
- **Run**: `go run examples/email_service.go`

For more details and patterns, see [examples/README.md](./examples/README.md).


## Setup

### Prerequisites

- **Go 1.25+**
- **NATS Server** (local or remote)

### Start NATS with Docker Compose

The easiest way to get NATS running is with Docker Compose:

```bash
docker-compose up -d
```

This starts NATS with:
- JetStream enabled for persistence
- HTTP monitoring on port 8222
- Data stored in Docker volume

Verify it's running:

```bash
curl http://localhost:8222/varz
```

For detailed Docker setup instructions, see [DOCKER.md](./DOCKER.md).

### Manual NATS Installation

If you prefer to run NATS manually:

```bash
# Docker
docker run -d --name nats-server -p 4222:4222 -p 8222:8222 nats:latest

# Or install locally: https://docs.nats.io/running-a-nats-service/installation
```

### Build & Test

```bash
go mod tidy
go build ./...
go vet ./...
```

## Integration Guide

To use this module in your Go project, see [USAGE.md](./USAGE.md) for:
- How to import the module
- Configuration options
- Full integration examples
- Common patterns

## Performance Tips

1. **Tune batch size**: 10-50 messages typical (adjust based on message size)
2. **Scale workers**: Start with CPU count, adjust for I/O-bound tasks
3. **Monitor logging**: Use `slog` levels to control verbosity
4. **Connection pooling**: Reuse Tasker instance across goroutines

## Troubleshooting

**Connection Issues:**
- Ensure NATS server is running
- Check URL format: `nats://host:port`
- Verify network connectivity

**Messages Not Processing:**
- Verify subject names match between producer and consumer
- Check `deliverGroup` names are consistent
- Monitor logs for timeout errors

**Performance Degradation:**
- Check `slog.Debug()` output for slow operations
- Increase `maxWorkers` if CPU is idle
- Monitor NATS server logs

## Contributing

Contributions welcome! Please ensure:
- Code passes `go vet`
- Follows Go idioms and conventions
- Includes error handling
- Updates documentation

## License

MIT License — See LICENSE file for details

## Next Steps

- 📖 Read [USAGE.md](./USAGE.md) for integration instructions
- 💡 Check [examples/](./examples/) for real-world patterns
- 📚 See [API.md](./API.md) for detailed API documentation
