package workspace

import (
	"strings"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

var zhCollator = collate.New(language.Chinese)

// NaturalLess compares two names with directory semantics: digits are compared
// numerically and Chinese text follows pinyin order (spec 11.5).
func NaturalLess(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		ca, cb := ra[i], rb[j]
		if unicode.IsDigit(ca) && unicode.IsDigit(cb) {
			si, sj := i, j
			for i < len(ra) && unicode.IsDigit(ra[i]) {
				i++
			}
			for j < len(rb) && unicode.IsDigit(rb[j]) {
				j++
			}
			na := strings.TrimLeft(string(ra[si:i]), "0")
			nb := strings.TrimLeft(string(rb[sj:j]), "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if ca != cb {
			sa := string(ca)
			sb := string(cb)
			if c := zhCollator.CompareString(sa, sb); c != 0 {
				return c < 0
			}
			return ca < cb
		}
		i++
		j++
	}
	return len(ra) < len(rb)
}
