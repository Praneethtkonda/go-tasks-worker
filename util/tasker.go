package util

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"nats-golang-worker/constants"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

type Tasker struct {
	conn   *nats.Conn
	js     jetstream.JetStream
	kv     jetstream.KeyValue
	stream string
}

func NewTasker(natsURL string, stream string, kvBucket string) (*Tasker, error) {
	conn, err := nats.Connect(natsURL)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to NATS: %w", err)
	}

	js, err := jetstream.New(conn)
	if err != nil {
		return nil, fmt.Errorf("failed to create JetStream context: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	kv, err := js.CreateOrUpdateKeyValue(ctx, jetstream.KeyValueConfig{
		Bucket: kvBucket,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create or update key-value store: %w", err)
	}

	return &Tasker{
		conn:   conn,
		js:     js,
		kv:     kv,
		stream: stream,
	}, nil
}

func (t *Tasker) Start() {
	slog.Info("NATS Tasker utility is running")
}

// getConsumer returns a consumer with specific configuration.
func (t *Tasker) getConsumer(subjects []string, deliverGroup string) (jetstream.Consumer, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	stream, err := t.js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:     t.stream,
		Subjects: subjects,
		MaxAge:   time.Duration(constants.MaxAgeJetStream) * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("stream creation failed: %w", err)
	}

	consumer, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable:   deliverGroup,
		AckPolicy: jetstream.AckExplicitPolicy,
	})
	if err != nil {
		return nil, fmt.Errorf("consumer creation failed: %w", err)
	}

	return consumer, nil
}

// Stop stops the Tasker gracefully.
func (t *Tasker) Stop() {
	t.conn.Drain()
	t.conn.Close()
	slog.Info("NATS Tasker utility is stopped")
}

// CreateTask creates a new task and persists the initial state.
func (t *Tasker) CreateTask(subject string, task *constants.NatsTask) (string, error) {
	taskID := uuid.New().String()
	slog.Info("creating task", slog.String("task_id", taskID))

	task.TaskID = taskID
	task.Status = string(constants.TaskStatusStarted)

	jsonData, err := json.Marshal(task)
	if err != nil {
		return "", fmt.Errorf("failed to marshal task to JSON: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err = t.kv.Put(ctx, taskID, jsonData)
	if err != nil {
		return "", fmt.Errorf("failed to store task in key-value store: %w", err)
	}

	_, err = t.js.Publish(ctx, subject, jsonData)
	if err != nil {
		return "", fmt.Errorf("failed to publish task to message store: %w", err)
	}

	return taskID, nil
}

// Register subscribes to task messages and invokes the provided callback.
func (t *Tasker) Register(subjects []string, deliverGroup string, fn func(*Tasker, jetstream.Msg)) error {
	if t == nil || fn == nil {
		return errors.New("invalid Tasker or callback function")
	}

	consumer, err := t.getConsumer(subjects, deliverGroup)
	if err != nil {
		return fmt.Errorf("failed to get consumer: %w", err)
	}

	cc, err := consumer.Consume(func(msg jetstream.Msg) {
		t.runCb(msg, fn)
	})
	if err != nil {
		return fmt.Errorf("failed to consume messages: %w", err)
	}

	defer cc.Stop()
	return nil
}

// runCb executes the callback function with a 2-minute timeout.
func (t *Tasker) runCb(msg jetstream.Msg, fn func(*Tasker, jetstream.Msg)) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	done := make(chan struct{})

	go func() {
		fn(t, msg)
		close(done)
	}()

	select {
	case <-ctx.Done():
		slog.Warn("callback function timed out", slog.String("error", ctx.Err().Error()))
		return fmt.Errorf("callback timeout: %w", ctx.Err())

	case <-done:
		slog.Debug("callback function completed successfully")
		return nil
	}
}

// runWorker is an internal method that processes messages in a worker goroutine.
func (t *Tasker) runWorker(
	subjects []string,
	deliverGroup string,
	maxBatchSize int,
	workerID int,
	activeWorkerWaitGroup *sync.WaitGroup,
	fn func(*Tasker, jetstream.Msg),
) {
	defer activeWorkerWaitGroup.Done()

	slog.Info("starting worker", slog.Int("worker_id", workerID))

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	// Handle graceful shutdown signal
	shutdownCh := make(chan struct{})
	go func() {
		sig := <-sigCh
		slog.Info("worker received signal", slog.Int("worker_id", workerID), slog.Any("signal", sig))
		close(shutdownCh)
	}()

	// Fetch messages
	consumer, err := t.getConsumer(subjects, deliverGroup)
	if err != nil {
		slog.Error("failed to get consumer", slog.Int("worker_id", workerID), slog.String("error", err.Error()))
		return
	}

	activeTasks := sync.WaitGroup{}

	for {
		select {
		case <-shutdownCh:
			slog.Info("worker shutting down", slog.Int("worker_id", workerID))
			activeTasks.Wait()
			return
		default:
		}

		msgs, err := consumer.Fetch(maxBatchSize, jetstream.FetchMaxWait(1*time.Second))
		if err != nil {
			slog.Debug("error fetching messages or no messages available",
				slog.Int("worker_id", workerID),
				slog.String("error", err.Error()))
			time.Sleep(1 * time.Second)
			continue
		}

		messages := msgs.Messages()
		for msg := range messages {
			activeTasks.Add(1)

			go func(msg jetstream.Msg) {
				defer activeTasks.Done()
				defer msg.Ack()

				slog.Debug("processing message", slog.Int("worker_id", workerID))
				t.runCb(msg, fn)
			}(msg)
		}

		if msgs.Error() != nil {
			slog.Error("error fetching messages",
				slog.Int("worker_id", workerID),
				slog.String("error", msgs.Error().Error()))
			continue
		}

		activeTasks.Wait()
	}
}

// RegisterForever registers to listen for batch task messages indefinitely.
func (t *Tasker) RegisterForever(
	subjects []string,
	deliverGroup string,
	maxWorkers int,
	maxBatchSize int,
	fn func(*Tasker, jetstream.Msg),
) {
	if t == nil || fn == nil {
		slog.Error("invalid Tasker or callback function")
		return
	}

	slog.Info("registering for messages",
		slog.Any("subjects", subjects),
		slog.String("deliver_group", deliverGroup),
		slog.Int("max_workers", maxWorkers))

	activeWorkerWaitGroup := sync.WaitGroup{}

	for i := 1; i <= maxWorkers; i++ {
		activeWorkerWaitGroup.Add(1)
		go t.runWorker(subjects, deliverGroup, maxBatchSize, i, &activeWorkerWaitGroup, fn)
	}

	activeWorkerWaitGroup.Wait()
}

// UpdateTask updates the provided task.
func (t *Tasker) UpdateTask(taskID string, modifiedPayload constants.NatsTask) error {
	slog.Info("updating task", slog.String("task_id", taskID))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	jsonData, err := json.Marshal(modifiedPayload)
	if err != nil {
		return fmt.Errorf("failed to marshal task payload to JSON: %w", err)
	}

	_, err = t.kv.Put(ctx, taskID, jsonData)
	if err != nil {
		return fmt.Errorf("failed to update task in key-value store: %w", err)
	}

	return nil
}

// GetTask retrieves task data by task ID.
func (t *Tasker) GetTask(taskID string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	entry, err := t.kv.Get(ctx, taskID)
	if err != nil {
		return "", fmt.Errorf("failed to retrieve task from key-value store: %w", err)
	}

	return string(entry.Value()), nil
}
