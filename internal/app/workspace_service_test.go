package app

import (
	"errors"
	"testing"

	"md-git-notes/internal/errs"
)

// Closing the native folder dialog is a decision, not a failure: the picker
// must answer "nothing chosen" so the UI stays quiet instead of toasting
// "操作失败".
func TestPickFolderTreatsCancelAsNoSelection(t *testing.T) {
	core, _ := pullTestCore(t)
	core.SetFolderPicker(func(string, string) (string, error) {
		return "", errors.New("cancelled by user")
	})

	res := NewWorkspaceService(core).PickFolder()
	if res.Code != errs.CodeOK {
		t.Fatalf("code = %d, want %d (message %q)", res.Code, errs.CodeOK, res.Message)
	}
	if picked, _ := res.Data.(string); picked != "" {
		t.Fatalf("picked = %q, want empty", picked)
	}
}

// A dialog that really fails must still be reported, so a broken picker is not
// silently mistaken for a cancellation.
func TestPickFolderKeepsRealDialogFailure(t *testing.T) {
	core, _ := pullTestCore(t)
	core.SetFolderPicker(func(string, string) (string, error) {
		return "", errors.New("dialog unavailable")
	})

	res := NewWorkspaceService(core).PickFolder()
	if res.Code == errs.CodeOK {
		t.Fatalf("code = %d, want a failure", res.Code)
	}
}
