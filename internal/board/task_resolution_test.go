package board

import (
	"path/filepath"
	"testing"
)

func TestResolveInputRequiredPreservesExecutionRecord(t *testing.T) {
	b := New(filepath.Join(t.TempDir(), "board.json"))
	task, err := b.UpsertTask("codex", "agy", "work", "input-required", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.UpdateTaskJob(task.TaskID, &TaskJob{Phase: JobInterrupted, LastError: "runtime stopped", Prompt: "# Instructions"}, nil); err != nil {
		t.Fatal(err)
	}
	input := TaskResolution{Outcome: "completed", Reason: "Merged separately", Evidence: "PR #42 merged", ResolvedBy: "user"}
	done, err := b.ResolveInputRequired(task.TaskID, input)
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
	retried, err := b.ResolveInputRequired(task.TaskID, input)
	if err != nil || retried.Resolution.ResolvedAt != done.Resolution.ResolvedAt {
		t.Fatalf("repeat changed the resolution: %+v, %v", retried, err)
	}
	input.Outcome = "canceled"
	if _, err := b.ResolveInputRequired(task.TaskID, input); err == nil {
		t.Fatal("overwrote a resolved task")
	}
}

func TestResolveInputRequiredRequiresValidSuccessor(t *testing.T) {
	b := New(filepath.Join(t.TempDir(), "board.json"))
	source, err := b.UpsertTask("codex", "agy", "old", "input-required", "", "")
	if err != nil {
		t.Fatal(err)
	}
	next, err := b.UpsertTask("user", "codex", "follow-up", "submitted", "", "")
	if err != nil {
		t.Fatal(err)
	}
	input := TaskResolution{Outcome: "handed-off", Reason: "New owner", Evidence: "Progress checkpoint", ResolvedBy: "user"}
	for _, invalid := range []string{"", source.TaskID, "missing"} {
		input.NextTaskID = invalid
		if _, err := b.ResolveInputRequired(source.TaskID, input); err == nil {
			t.Errorf("accepted successor %q", invalid)
		}
	}
	input.NextTaskID = next.TaskID
	result, err := b.ResolveInputRequired(source.TaskID, input)
	if err != nil || result.State != "canceled" || result.Resolution == nil || result.Resolution.NextTaskID != next.TaskID {
		t.Fatalf("unexpected handoff: %+v, %v", result, err)
	}
	got, err := b.GetTask(next.TaskID)
	if err != nil || got.State != "submitted" || got.Resolution != nil {
		t.Fatalf("handoff mutated successor: %+v, %v", got, err)
	}
}
