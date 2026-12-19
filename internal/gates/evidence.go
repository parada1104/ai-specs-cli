package gates

import "regexp"

// The shared shapes the grader reads. Verification evidence itself is the verify
// receipt (receipt.go); these are the date and heading shapes other graders use.
var (
	sectionHeadingRe = regexp.MustCompile(`^[ ]{0,3}#{1,6}(?:[ \t]+|$)`)
	dateRe           = regexp.MustCompile(`^\d{4}-(?:0[1-9]|1[0-2])-(?:0[1-9]|[12]\d|3[01])$`)
)
