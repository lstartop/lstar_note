package auth

import "testing"

// A pasted address easily carries the ".git" suffix twice (the placeholder
// shows one, and the copied link already has it). Asking the server for
// "my_note.git.git" answers 404, which reads like a missing repository.
func TestParseRemoteURLCollapsesRepeatedSuffix(t *testing.T) {
	for _, raw := range []string{
		"https://gitee.com/lstartop/my_note.git.git",
		"https://gitee.com/lstartop/my_note.git",
		"https://gitee.com/lstartop/my_note",
	} {
		_, owner, repo, normalized, err := ParseRemoteURL(raw)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if owner != "lstartop" || repo != "my_note" {
			t.Fatalf("%s: owner=%q repo=%q", raw, owner, repo)
		}
		if want := "https://gitee.com/lstartop/my_note.git"; normalized != want {
			t.Fatalf("%s: normalized=%q, want %q", raw, normalized, want)
		}
	}
}
