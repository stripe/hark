package changelog

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/stripe/hark/changefile"
)

// A copy of the lint rules that could cause a changefile to fail to import.
// Duplicates these upstream rules:
// 1. no curly quotes (‘ ’ “ ”). Fixable with --fix.
// 2. link text isn't exactly "here", "click here", "this page", or "this link", ignoring case and emphasis.

var (
	curlyQuoteRegex = regexp.MustCompile(`[‘’“”]`)
	// link text, for both inline (`[text](url)`) and reference (`[text][ref]`) links
	linkTextRegex = regexp.MustCompile(`\[([^\]]+)\][(\[]`)
	emphasisRegex = regexp.MustCompile(`[*_]+`)
)

var genericLinkText = []string{"click here", "here", "this page", "this link"}

var straightQuotes = strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`)

// fixableError is a problem `hark validate --fix` repairs.
type fixableError struct{ error }

func isFixable(err error) bool {
	var f fixableError
	return errors.As(err, &f)
}

// docsStyleField is a changefile field docs renders as prose.
type docsStyleField struct {
	name string
	text *string
}

func docsStyleFields(cf *changefile.Changefile) []docsStyleField {
	return []docsStyleField{{"title", &cf.Title}, {"section", &cf.Section}, {"body", &cf.Body}}
}

// checkDocsStyle reports prose in the title, section, and body that docs CI would reject.
func checkDocsStyle(cf *changefile.Changefile) []error {
	var errs []error
	for _, field := range docsStyleFields(cf) {
		for n, line := range strings.Split(*field.text, "\n") {
			for _, problem := range docsStyleProblems(line) {
				errs = append(errs, fmt.Errorf("%s line %d: %w", field.name, n+1, problem))
			}
		}
	}
	return errs
}

// fixDocsStyle straightens curly quotes in the title, section, and body, reporting whether
// anything changed.
func fixDocsStyle(cf *changefile.Changefile) (changed bool) {
	for _, field := range docsStyleFields(cf) {
		fixed := straightQuotes.Replace(*field.text)
		if fixed != *field.text {
			*field.text = fixed
			changed = true
		}
	}
	return changed
}

// docsStyleProblems describes everything docs CI would reject in one line.
func docsStyleProblems(line string) []error {
	var problems []error
	for _, q := range curlyQuoteRegex.FindAllString(line, -1) {
		problems = append(problems, fixableError{fmt.Errorf(
			"replace the curly quote %s with a straight one (%s)", q, straightQuotes.Replace(q))})
	}
	for _, m := range linkTextRegex.FindAllStringSubmatch(line, -1) {
		text := strings.TrimSpace(emphasisRegex.ReplaceAllString(m[1], ""))
		for _, generic := range genericLinkText {
			if strings.EqualFold(text, generic) {
				problems = append(problems, fmt.Errorf("link text %q is too generic; describe where the link goes", text))
			}
		}
	}
	return problems
}
