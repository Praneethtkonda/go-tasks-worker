package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"time"

	"nats-golang-worker/constants"
	"nats-golang-worker/util"
	"github.com/nats-io/nats.go/jetstream"
)

// Example 4: Email Service
// Complete email delivery system with task tracking and status updates.
//
// This example shows a production-ready pattern with:
// - Task creation with structured payload
// - Status tracking (PENDING -> SENT -> FAILED)
// - Task retrieval and monitoring
// - Error handling and recovery
//
// Usage:
//   Terminal 1: go run examples/email_service.go
//   Terminal 2: go run examples/email_service.go (another instance as producer)
func main() {
	// Initialize the Tasker
	tasker, err := util.NewTasker(
		"nats://localhost:4222",
		"email-stream",
		"email-kv",
	)
	if err != nil {
		slog.Error("initialization failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer tasker.Stop()

	tasker.Start()

	// Check if this is a producer or consumer by checking environment
	// For simplicity, we'll alternate: first run produces, second consumes
	// In production, these would be separate services
	isProducer := os.Getenv("PRODUCER") == "1"

	if isProducer {
		runProducer(tasker)
	} else {
		runConsumer(tasker)
	}
}

// Email task structure
type EmailPayload struct {
	Recipient string `json:"recipient"`
	Subject   string `json:"subject"`
	Body      string `json:"body"`
}

// Producer creates email tasks
func runProducer(tasker *util.Tasker) {
	slog.Info("running as email producer")

	recipients := []string{
		"alice@example.com",
		"bob@example.com",
		"charlie@example.com",
	}

	for i := 0; i < 3; i++ {
		for _, recipient := range recipients {
			task := &constants.NatsTask{
				Status: "PENDING",
				Payload: EmailPayload{
					Recipient: recipient,
					Subject:   fmt.Sprintf("Email #%d", i+1),
					Body:      fmt.Sprintf("Hello %s! This is email #%d", recipient, i+1),
				},
			}

			taskID, err := tasker.CreateTask("email.send", task)
			if err != nil {
				slog.Error("failed to create email task", slog.String("error", err.Error()))
				continue
			}

			slog.Info("email task created",
				slog.String("task_id", taskID),
				slog.String("recipient", recipient))

			time.Sleep(500 * time.Millisecond)
		}
	}

	slog.Info("all email tasks created, producer exiting")

	// Keep running for a bit to let consumer process
	time.Sleep(5 * time.Second)
}

// Consumer processes email tasks
func runConsumer(tasker *util.Tasker) {
	slog.Info("running as email consumer (worker)")

	emailWorker := func(t *util.Tasker, msg jetstream.Msg) {
		var task constants.NatsTask
		err := json.Unmarshal(msg.Data(), &task)
		if err != nil {
			slog.Error("failed to unmarshal email task", slog.String("error", err.Error()))
			return
		}

		// Parse the email payload
		var email EmailPayload
		if payload, ok := task.Payload.(map[string]interface{}); ok {
			email.Recipient = payload["recipient"].(string)
			email.Subject = payload["subject"].(string)
			email.Body = payload["body"].(string)
		} else {
			slog.Error("invalid email payload")
			return
		}

		slog.Info("sending email",
			slog.String("task_id", task.TaskID),
			slog.String("to", email.Recipient),
			slog.String("subject", email.Subject))

		// Simulate sending email
		time.Sleep(1 * time.Second)

		// Update task status to SENT
		task.Status = "SENT"
		task.Payload = map[string]interface{}{
			"sent_at": time.Now().Format(time.RFC3339),
			"email":   email,
		}

		err = t.UpdateTask(task.TaskID, task)
		if err != nil {
			slog.Error("failed to update email task",
				slog.String("task_id", task.TaskID),
				slog.String("error", err.Error()))

			// Mark as failed
			task.Status = "FAILED"
			t.UpdateTask(task.TaskID, task)
			return
		}

		slog.Info("email sent successfully",
			slog.String("task_id", task.TaskID),
			slog.String("recipient", email.Recipient))

		// Optionally: retrieve and verify the task was updated
		storedData, _ := t.GetTask(task.TaskID)
		if storedData != "" {
			slog.Debug("verified task stored",
				slog.String("task_id", task.TaskID),
				slog.String("data_length", fmt.Sprintf("%d bytes", len(storedData))))
		}
	}

	// Start email workers with 3 concurrent workers
	slog.Info("starting email consumer with 3 workers")

	tasker.RegisterForever(
		[]string{"email.send"},
		"email-workers",
		3,   // 3 concurrent email workers
		5,   // process 5 emails at a time
		emailWorker,
	)

	slog.Info("email consumer stopped")
}
