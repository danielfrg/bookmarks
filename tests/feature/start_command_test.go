package feature_test

import (
	"os"
	"slices"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/process"
	"go.laravel.com/processtest"

	"app/tests"
)

func ranCommands(processes *processtest.Fake) [][]string {
	var ran [][]string
	for _, cmd := range processes.Ran() {
		ran = append(ran, cmd.Args)
	}

	return ran
}

func TestStartMigratesThenRunsTheServerAndTheQueueWorker(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client).Respond("*", processtest.AnswerFunc(func(cmd *process.Command) processtest.Answer {
		return processtest.Result{ErrorOutput: "ran " + cmd.Args[0] + "\n"}
	}))

	client.Command("start", laraveltest.Signal(os.Interrupt)).
		AssertSuccessful().
		AssertErrorOutputContains("ran migrate").
		AssertErrorOutputContains("ran serve").
		AssertErrorOutputContains("ran queue:work").
		AssertErrorOutputMissing("stopping")

	want := [][]string{{"migrate", "--force"}, {"serve"}, {"queue:work"}}
	if got := ranCommands(processes); !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("ran %v, want %v", got, want)
	}

	// The children are this same binary, and the long-running ones have no time limit.
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range processes.Ran() {
		if cmd.Program != binary {
			t.Errorf("ran %q, want this binary", cmd.Program)
		}
		if cmd.Args[0] != "migrate" && cmd.Timeout != 0 {
			t.Errorf("%s has a timeout of %s", cmd.Args[0], cmd.Timeout)
		}
	}
}

func TestStartFailsWhenTheServerOrTheWorkerStopsOnItsOwn(t *testing.T) {
	client := tests.New(t)
	processtest.New(client)

	client.Command("start").
		AssertExitCode(1).
		AssertErrorOutputContains("stopped; stopping.")
}

func TestStartRunsNothingWhenMigratingFails(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client).Respond("* migrate --force", processtest.Result{
		ErrorOutput: "no such table\n",
		ExitCode:    1,
	})

	client.Command("start").
		AssertExitCode(1).
		AssertErrorOutputContains("no such table")

	if got := ranCommands(processes); len(got) != 1 {
		t.Fatalf("ran %v, want only the migration", got)
	}
}
