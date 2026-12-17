package changelog

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stripe/hark/changefile"
)

func TestCheckDocsStyle_ReportsWhatDocsRejects(t *testing.T) {
	cf := &changefile.Changefile{
		Title: "Fix the customer’s “default” card",
		Body:  "* See [here](https://example.com), [**this page**][ref], and [This Link](/x)",
	}

	assert.Equal(t, []string{
		"title line 1: replace the curly quote ’ with a straight one (')",
		`title line 1: replace the curly quote “ with a straight one (")`,
		`title line 1: replace the curly quote ” with a straight one (")`,
		`body line 1: link text "here" is too generic; describe where the link goes`,
		`body line 1: link text "this page" is too generic; describe where the link goes`,
		`body line 1: link text "This Link" is too generic; describe where the link goes`,
	}, errorStrings(checkDocsStyle(cf)))
}

func TestCheckDocsStyle_AllowsWhatDocsAccepts(t *testing.T) {
	cf := &changefile.Changefile{
		Title: "Set `label` to `\"Pay\"`",
		Body:  "It's a \"quoted\" value. See [the code fence docs here](/markdoc), the [`here`](/api) param, and [Checkout](/here).",
	}

	assert.Empty(t, checkDocsStyle(cf))
}

func errorStrings(errs []error) []string {
	out := make([]string, len(errs))
	for i, err := range errs {
		out[i] = err.Error()
	}
	return out
}
