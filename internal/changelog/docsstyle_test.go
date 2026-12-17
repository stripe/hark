package changelog

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stripe/hark/changefile"
)

func TestCheckDocsStyle_ReportsWhatDocsRejects(t *testing.T) {
	cf := &changefile.Changefile{
		Title: "Fix the customer’s “default” card",
		Body:  "* See [here](https://example.com), [**this page**][ref], and [This Link](/x)\n\n![diagram](./docs/diagram.png) and ![][logo]",
	}

	assert.Equal(t, []string{
		"title line 1: replace the curly quote ’ with a straight one (')",
		`title line 1: replace the curly quote “ with a straight one (")`,
		`title line 1: replace the curly quote ” with a straight one (")`,
		`body line 1: link text "here" is too generic; describe where the link goes`,
		`body line 1: link text "this page" is too generic; describe where the link goes`,
		`body line 1: link text "This Link" is too generic; describe where the link goes`,
		"body line 3: remove the image ![diagram](./docs/diagram.png), since the docs changelog can't render images",
		"body line 3: remove the image ![][logo], since the docs changelog can't render images",
	}, errorStrings(checkDocsStyle(cf)))
}

// An image's alt text isn't link text, so a generic one is only reported as an image.
func TestCheckDocsStyle_ReportsAnImageWithGenericAltTextOnce(t *testing.T) {
	cf := &changefile.Changefile{Title: "Add widgets", Body: "![here](/screenshot.png)"}

	assert.Equal(t, []string{
		"body line 1: remove the image ![here](/screenshot.png), since the docs changelog can't render images",
	}, errorStrings(checkDocsStyle(cf)))
}

func TestCheckDocsStyle_AllowsWhatDocsAccepts(t *testing.T) {
	cf := &changefile.Changefile{
		Title: "Set `label` to `\"Pay\"`",
		Body:  "It's a \"quoted\" value. See [the docs here](/markdoc), [Checkout][ref], [Checkout](/here), \\[here](/x), and the `!` operator!",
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
