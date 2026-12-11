package commands

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/process"
)

// Shorter than a container runtime's own grace period, which is 30 seconds by default, so the
// server and the worker finish on their own before the container is killed.
const stopGrace = 25 * time.Second

// Start runs the whole app in one place: it migrates the database, then runs the server and a
// queue worker together. When either stops, so does the other, so a container restarts as one.
type Start struct{}

func (*Start) Name() string { return "start" }
func (*Start) Description() string {
	return "Migrate the database, then run the server and a queue worker"
}
func (*Start) LongRunning() bool    { return true }
func (*Start) Signals() []os.Signal { return console.ShutdownSignals() }

func (*Start) Run(ctx context.Context, c *console.Console) error {
	binary, err := os.Executable()
	if err != nil {
		return err
	}

	// A migration over a large database may take long, and one cut short is worse than a slow start...
	_, err = process.Timeout(0).
		Stdout(c.Stderr()).
		Stderr(c.Stderr()).
		EnsureSuccessful().
		Run(ctx, binary, "migrate", "--force")
	if err != nil {
		return err
	}

	server, err := run(ctx, c, binary, "serve")
	if err != nil {
		return err
	}
	worker, err := run(ctx, c, binary, "queue:work")
	if err != nil {
		_, stopErr := server.Stop(stopGrace)

		return errors.Join(err, stopErr)
	}

	asked := false
	select {
	case <-c.Signals:
		asked = true
	case <-server.Done():
	case <-worker.Done():
	}
	if !asked {
		asked = shutdownRequested(c)
	}
	if !asked {
		stopped := "server"
		if !finished(server) {
			stopped = "queue worker"
		}
		c.Errorf("The %s stopped; stopping.", stopped)
	}

	var serverErr, workerErr error
	var stopping sync.WaitGroup
	stopping.Go(func() { _, serverErr = server.Stop(stopGrace) })
	stopping.Go(func() { _, workerErr = worker.Stop(stopGrace) })
	stopping.Wait()

	if err := errors.Join(serverErr, workerErr); err != nil {
		return err
	}
	if !asked {
		return console.Exit(1)
	}

	return nil
}

func run(ctx context.Context, c *console.Console, binary, command string) (*process.Running, error) {
	running, err := process.Timeout(0).
		Quietly().
		Stdout(c.Stderr()).
		Stderr(c.Stderr()).
		Start(ctx, binary, command)
	if err != nil {
		return nil, err
	}

	// The output goes straight to the log, so nothing is left to read later: a started process
	// keeps what nobody has read, which for one that runs for months is all of its log.
	go func() {
		for range running.Chunks(ctx) {
		}
	}()

	return running, nil
}

// A shutdown asked for at the moment a child stops still counts as asked.
func shutdownRequested(c *console.Console) bool {
	select {
	case <-c.Signals:
		return true
	default:
		return false
	}
}

func finished(running *process.Running) bool {
	select {
	case <-running.Done():
		return true
	default:
		return false
	}
}
