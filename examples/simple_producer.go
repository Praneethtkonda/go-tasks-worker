package main

import (
	"log/slog"
	"os"

	"nats-golang-worker/constants"
	"nats-golang-worker/util"
)

// Example 1: Simple Task Producer
// Shows how to initialize the Tasker and create tasks.
//
// This is the simplest example - just enqueue work and move on.
//
// Usage:
//   go run examples/simple_producer.go
func main() {
	// Initialize the Tasker
	tasker, err := util.NewTasker(
		"nats://localhost:4222",  // NATS URL
		"tasks-stream",           // Stream name
		"tasks-kv",              // KV bucket name
	)
	if err != nil {
		slog.Error("initialization failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer tasker.Stop()

	tasker.Start()

	// Create a simple notification task
	task := &constants.NatsTask{
		Status: "PENDING",
		Payload: map[string]interface{}{
			"user_id": 123,
			"action":  "send_email",
			"email":   "user@example.com",
			"message": "Welcome to our service!",
		},
	}

	// Publish the task to a subject
	taskID, err := tasker.CreateTask("user.notifications", task)
	if err != nil {
		slog.Error("failed to create task", slog.String("error", err.Error()))
		os.Exit(1)
	}

	slog.Info("task created successfully",
		slog.String("task_id", taskID),
		slog.String("subject", "user.notifications"))

	// Task is now in the queue waiting for a consumer to process it
}
