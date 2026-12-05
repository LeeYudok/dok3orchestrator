package board

import (
	"path/filepath"
	"testing"
)

func TestResolveTaskPreservesExecutionRecord(t *testing.T) {
	b := New(filepath.Join(t.TempDir(), "board.json"))
	task, err := b.UpsertTask("codex", "agy", "work", "input-required", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.UpdateTaskJob(task.TaskID, &TaskJob{Phase: JobInterrupted, LastError: "runtime stopped", Prompt: "# Instructions"}, nil); err != nil {
		t.Fatal(err)
	}
	input := TaskResolution{Outcome: "completed", Reason: "Merged separately", Evidence: "PR #42 merged", ResolvedBy: "user"}
	done, err := b.ResolveTask(task.TaskID, input)
	if err != nil {
		t.Fatal(err)
	}
	if done.State != "completed" || done.Job.Phase != JobDone || done.Job.LastError != "runtime stopped" ||
		done.Job.Prompt != "# Instructions" || done.Resolution == nil || done.Resolution.Evidence != input.Evidence {
		t.Fatalf("unexpected resolved task: %+v", done)
	}
	if _, err := b.UpsertTask("", "", "", "working", task.TaskID, ""); err == nil {
		t.Fatal("ordinary state update reopened a resolved task")
	}
	retried, err := b.ResolveTask(task.TaskID, input)
	if err != nil || retried.Resolution.ResolvedAt != done.Resolution.ResolvedAt {
		t.Fatalf("repeat changed the resolution: %+v, %v", retried, err)
	}
	input.Outcome = "canceled"
	if _, err := b.ResolveTask(task.TaskID, input); err == nil {
		t.Fatal("overwrote a resolved task")
	}
}

func TestResolveTaskRequiresOutcomeForStoppedSubmittedJob(t *testing.T) {
	b := New(filepath.Join(t.TempDir(), "board.json"))
	proof := TaskResolution{Outcome: "completed", Reason: "Implementation merged", Evidence: "Merged PR #42", ResolvedBy: "user"}
	for _, tc := range []struct {
		name string
		job  *TaskJob
	}{
		{"message", nil},
		{"stopped", &TaskJob{Phase: JobDone, Prompt: "Original instructions"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task, err := b.UpsertTask("codex", "agy", "work", "submitted", "", "")
			if err != nil {
				t.Fatal(err)
			}
			if tc.job != nil {
				if _, err := b.UpdateTaskJob(task.TaskID, tc.job, nil); err != nil {
					t.Fatal(err)
				}
				if _, err := b.CancelActiveTask(task.TaskID); err == nil {
					t.Fatal("canceled a stopped job without recording evidence")
				}
				if _, err := b.UpsertTask("", "", "", "completed", task.TaskID, ""); err == nil {
					t.Fatal("updated a stopped job without recording evidence")
				}
				if _, err := b.SendMessage("agy", "codex", "status", "reply", task.TaskID); err != nil {
					t.Fatalf("could not record a message for the stopped job: %v", err)
				}
			}
			done, err := b.ResolveTask(task.TaskID, proof)
			if tc.job == nil {
				if err == nil {
					t.Fatal("accepted resolution for a message")
				}
				return
			}
			if err != nil || done.Resolution == nil || done.State != "completed" || done.Job.Prompt != tc.job.Prompt {
				t.Fatalf("resolved task = %+v, %v", done, err)
			}
		})
	}
}

func TestResolveTaskRequiresValidSuccessor(t *testing.T) {
	b := New(filepath.Join(t.TempDir(), "board.json"))
	source, err := b.UpsertTask("codex", "agy", "old", "input-required", "", "")
	if err != nil {
		t.Fatal(err)
	}
	next, err := b.EnqueueTask("user", "follow-up", TaskQueue{Prompt: "Finish the follow-up"})
	if err != nil {
		t.Fatal(err)
	}
	input := TaskResolution{Outcome: "handed-off", Reason: "New owner", Evidence: "Progress checkpoint", ResolvedBy: "user"}
	message, err := b.SendMessage("codex", "agy", "status", "sync", "")
	if err != nil {
		t.Fatal(err)
	}
	stopped, err := b.UpsertTask("codex", "agy", "stopped", "submitted", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.UpdateTaskJob(stopped.TaskID, &TaskJob{Phase: JobDone}, nil); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", source.TaskID, "missing", message.TaskID, stopped.TaskID} {
		input.NextTaskID = invalid
		if _, err := b.ResolveTask(source.TaskID, input); err == nil {
			t.Errorf("accepted successor %q", invalid)
		}
	}
	input.NextTaskID = next.TaskID
	result, err := b.ResolveTask(source.TaskID, input)
	if err != nil || result.State != "canceled" || result.Resolution == nil || result.Resolution.NextTaskID != next.TaskID {
		t.Fatalf("unexpected handoff: %+v, %v", result, err)
	}
	got, err := b.GetTask(next.TaskID)
	if err != nil || got.State != "submitted" || got.Resolution != nil {
		t.Fatalf("handoff mutated successor: %+v, %v", got, err)
	}
}
