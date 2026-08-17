# Examples

This directory contains practical examples of how to use the go-tasks-worker module.

## Available Examples

### 1. [simple_producer.go](./simple_producer.go)
Basic task creation. Shows how to initialize the Tasker and create tasks.

**Use case:** Any application that needs to enqueue work for background processing.

**Key concepts:**
- Initializing `NewTasker`
- Creating tasks with `CreateTask`
- Proper error handling and cleanup

```bash
go run examples/simple_producer.go
```

### 2. [simple_consumer.go](./simple_consumer.go)
Process tasks one at a time. Shows single-threaded task processing.

**Use case:** Simple workloads where serial processing is sufficient.

**Key concepts:**
- Subscribing with `Register`
- Unmarshaling task data
- Updating task status

```bash
go run examples/simple_consumer.go
```

### 3. [worker_pool.go](./worker_pool.go)
Parallel task processing with multiple workers. Demonstrates scalable workload distribution.

**Use case:** High-volume task processing requiring parallelism.

**Key concepts:**
- `RegisterForever` for worker pools
- Configuring worker count and batch size
- Graceful shutdown

```bash
go run examples/worker_pool.go
```

### 4. [email_service.go](./email_service.go)
Complete email delivery system with task tracking and status updates.

**Use case:** Production email service with state management.

**Key concepts:**
- Full task lifecycle (create → process → update)
- Task retrieval with `GetTask`
- Complex payload handling
- Error recovery

```bash
go run examples/email_service.go
```

### 5. [order_processing.go](./order_processing.go)
Multi-stage order processing pipeline with status tracking.

**Use case:** E-commerce order fulfillment system.

**Key concepts:**
- Multiple subjects for different stages
- Worker coordination
- Task status progression
- Payload transformation

```bash
go run examples/order_processing.go
```

## Prerequisites

Before running any example:

1. **Start NATS Server**
   ```bash
   docker run -d --name nats-server -p 4222:4222 nats:latest
   ```

2. **Verify connection**
   ```bash
   nats-cli ping nats://localhost:4222
   ```

3. **Install dependencies**
   ```bash
   go mod download
   ```

## Running Examples

Each example is self-contained and can be run independently:

```bash
cd go-tasks-worker
go run examples/simple_producer.go
```

Some examples (consumers) run indefinitely waiting for tasks. Open another terminal to send tasks while the consumer is running:

```bash
# Terminal 1: Start consumer
go run examples/simple_consumer.go

# Terminal 2: Send tasks
go run examples/simple_producer.go
```

## Testing Combinations

### Producer + Consumer Pattern

```bash
# Terminal 1: Start consumer
go run examples/simple_consumer.go

# Terminal 2: Create tasks multiple times
go run examples/simple_producer.go
go run examples/simple_producer.go
```

### Worker Pool Pattern

```bash
# Terminal 1: Start worker pool (processes 5 at a time)
go run examples/worker_pool.go

# Terminal 2: Create multiple tasks
for i in {1..20}; do
  go run examples/simple_producer.go
done
```

### Email Service Example

```bash
# Terminal 1: Start email workers
go run examples/email_service.go

# Terminal 2: Check status of sent emails
# Modify email_service.go to query GetTask() results
```

## Configuration

Each example can be customized by editing environment variables or constants:

```go
const (
	natsURL    = "nats://localhost:4222"
	streamName = "tasks-stream"
	kvBucket   = "tasks-kv"
)
```

For NATS running on different hosts:

```bash
NATS_URL=nats://192.168.1.100:4222 go run examples/simple_producer.go
```

## Common Patterns

### Pattern 1: Fire and Forget
Create a task and don't wait for result:
```go
taskID, _ := tasker.CreateTask("process.data", task)
fmt.Println("Task queued:", taskID)
```

### Pattern 2: Request-Response Simulation
Create task and poll for result:
```go
taskID, _ := tasker.CreateTask("compute.result", task)
// ... wait ...
result, _ := tasker.GetTask(taskID)
```

### Pattern 3: Multi-Stage Pipeline
Route tasks through different subjects:
```go
tasker.CreateTask("orders.validate", order)     // Stage 1
// Consumer updates to:
tasker.CreateTask("orders.payment", order)      // Stage 2
// Consumer updates to:
tasker.CreateTask("orders.shipping", order)     // Stage 3
```

## Troubleshooting

### "connection refused"
- Ensure NATS server is running: `docker ps | grep nats`
- Check URL is correct: `nats://localhost:4222`

### "no messages"
- Verify consumer started before producer
- Check subject names match between producer and consumer
- Verify deliverGroup name is consistent

### "timeout errors"
- Increase `maxBatchSize` to process more at once
- Add more workers if CPU is underutilized
- Check callback function isn't hanging

## Next Steps

1. Run `simple_producer.go` to understand task creation
2. Run `simple_consumer.go` to see task processing
3. Try `worker_pool.go` for parallel processing
4. Study `email_service.go` for a real-world pattern
5. Adapt examples to your use case

---

**More Information:** See [README.md](../README.md) for API documentation and [USAGE.md](../USAGE.md) for integration guide.
