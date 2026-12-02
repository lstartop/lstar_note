package app

import "testing"

// Pictures are named after the note's millisecond stamp (its id) so renaming
// the title never breaks the link between an image and its article.
func TestAssetNoteID(t *testing.T) {
	cases := map[string]string{
		"":                         "image",
		"土拍-2611261023.md":         "2611261023", // legacy 10 digit stamp
		"土拍-1732600000123.md":      "1732600000123",
		"资料/土拍-1732600000123-2.md": "1732600000123",
		"a/b/旅行 日记.md":             "旅行-日记",
		"notes/plain.md":           "plain",
		"导出/报告:2026?.md":           "报告-2026",
	}
	for input, want := range cases {
		if got := assetNoteID(input); got != want {
			t.Errorf("assetNoteID(%q) = %q, want %q", input, got, want)
		}
	}
}
