package main

import (
	"encoding/json"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nats-golang-worker/constants"
	"nats-golang-worker/util"
	"github.com/nats-io/nats.go/jetstream"
)

// Example 2: Simple Task Consumer
// Shows how to process tasks one at a time.
//
// This example demonstrates the basic consumer pattern where tasks
// are processed sequentially. Good for simple workloads.
//
// Usage:
//   Terminal 1: go run examples/simple_consumer.go
//   Terminal 2: go run examples/simple_producer.go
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

	// Define a callback function to process each task
	processTask := func(t *util.Tasker, msg jetstream.Msg) {
		var task constants.NatsTask
		err := json.Unmarshal(msg.Data(), &task)
		if err != nil {
			slog.Error("failed to unmarshal task", slog.String("error", err.Error()))
			return
		}

		slog.Info("processing task",
			slog.String("task_id", task.TaskID),
			slog.String("status", task.Status))

		// Extract payload
		if payload, ok := task.Payload.(map[string]interface{}); ok {
			action := payload["action"].(string)
			email := payload["email"].(string)

			slog.Info("executing action",
				slog.String("action", action),
				slog.String("email", email))

			// Simulate processing delay
			time.Sleep(1 * time.Second)
		}

		// Update task status to completed
		task.Status = "COMPLETED"
		err = t.UpdateTask(task.TaskID, task)
		if err != nil {
			slog.Error("failed to update task",
				slog.String("task_id", task.TaskID),
				slog.String("error", err.Error()))
			return
		}

		slog.Info("task completed",
			slog.String("task_id", task.TaskID))
	}

	// Subscribe to tasks and process them
	err = tasker.Register(
		[]string{"user.notifications"},  // Subjects to listen to
		"notification-processor",        // Consumer group
		processTask,                      // Callback function
	)
	if err != nil {
		slog.Error("failed to register processor", slog.String("error", err.Error()))
		os.Exit(1)
	}

	// Setup graceful shutdown
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	sig := <-sigCh

	slog.Info("received signal, shutting down", slog.Any("signal", sig))
}
