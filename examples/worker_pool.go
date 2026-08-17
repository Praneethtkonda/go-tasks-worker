package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"sync"
	"time"

	"nats-golang-worker/constants"
	"nats-golang-worker/util"
	"github.com/nats-io/nats.go/jetstream"
)

// Example 3: Worker Pool
// Shows how to process tasks in parallel using multiple workers.
//
// This example demonstrates the RegisterForever pattern which spawns
// multiple worker goroutines for parallel task processing.
//
// Usage:
//   Terminal 1: go run examples/worker_pool.go
//   Terminal 2: Create multiple tasks with simple_producer.go
func main() {
	// Initialize the Tasker
	tasker, err := util.NewTasker(
		"nats://localhost:4222",
		"tasks-stream",
		"tasks-kv",
	)
	if err != nil {
		slog.Error("initialization failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer tasker.Stop()

	tasker.Start()

	// Track processed tasks
	var mu sync.Mutex
	processedCount := 0

	// Define the worker callback function
	// This will be called by multiple workers in parallel
	workerCallback := func(t *util.Tasker, msg jetstream.Msg) {
		var task constants.NatsTask
		err := json.Unmarshal(msg.Data(), &task)
		if err != nil {
			slog.Error("failed to unmarshal task", slog.String("error", err.Error()))
			return
		}

		slog.Info("worker processing task",
			slog.String("task_id", task.TaskID))

		// Simulate heavy processing work
		processingTime := time.Duration(2+len(task.TaskID)%3) * time.Second
		slog.Debug("simulating work",
			slog.String("task_id", task.TaskID),
			slog.Duration("duration", processingTime))

		time.Sleep(processingTime)

		// Update task status
		task.Status = "PROCESSED"
		err = t.UpdateTask(task.TaskID, task)
		if err != nil {
			slog.Error("failed to update task",
				slog.String("task_id", task.TaskID),
				slog.String("error", err.Error()))
			return
		}

		// Track progress
		mu.Lock()
		processedCount++
		mu.Unlock()

		slog.Info("task completed",
			slog.String("task_id", task.TaskID),
			slog.Int("total_processed", processedCount))
	}

	slog.Info("starting worker pool",
		slog.Int("max_workers", 5),
		slog.Int("max_batch_size", 10))

	// Start worker pool
	// - Listens on two subjects
	// - 5 concurrent workers
	// - Fetches 10 messages at a time
	// - This call blocks until workers are stopped (via signal)
	tasker.RegisterForever(
		[]string{"user.notifications", "orders.process"},  // Subjects
		"heavy-workers",                                   // Consumer group
		5,   // maxWorkers - number of concurrent workers
		10,  // maxBatchSize - messages to fetch per batch
		workerCallback,
	)

	slog.Info("worker pool stopped")
}
