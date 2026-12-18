package changelog

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/stripe/hark/changefile"
)

// A copy of the lint rules that could cause a changefile to fail to import.
// Duplicates these upstream rules:
// 1. no curly quotes (‘ ’ “ ”), which Vale rejects. Fixable with --fix.
// 2. link text isn't exactly "here", "click here", "this page", or "this link", ignoring case and
//    emphasis, which Vale rejects.
// 3. no Markdown images, which the docs translation extractor can't handle.
// 4. no links in titles, which docs renders as plain text.
//
// They only apply to SDKs, since only SDK changefiles are imported into docs.

var (
	curlyQuoteRegex = regexp.MustCompile(`[‘’“”]`)
	// link text, for both inline (`[text](url)`) and reference (`[text][ref]`) links. The
	// leading character keeps images (`![alt](url)`) and escaped brackets (`\[text]`) out.
	linkTextRegex = regexp.MustCompile(`(?:^|[^!\\])\[([^\]]+)\][(\[]`)
	emphasisRegex = regexp.MustCompile(`[*_]+`)
	// inline (`![alt](url)`) and reference (`![alt][ref]`) images
	imageRegex = regexp.MustCompile(`!\[[^\]]*\](?:\([^)]*\)|\[[^\]]*\])`)
	// a link in a title: inline (`[text](url)`), an autolink (`<url>`), or a bare URL, which
	// GitHub renders as a link
	titleLinkRegex = regexp.MustCompile(`\[[^\]]*\]\([^)\s]+(?:\s+"[^"]*")?\)|<https?://[^>\s]+>|https?://[^\s<>()\[\]"]+`)
	linkURLRegex   = regexp.MustCompile(`https?://[^\s<>()\[\]"]+`)
)

var genericLinkText = []string{"click here", "here", "this page", "this link"}

var straightQuotes = strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`)

// docsStyleField is a changefile field docs renders as prose.
type docsStyleField struct {
	name string
	text *string
}

func docsStyleFields(cf *changefile.Changefile) []docsStyleField {
	return []docsStyleField{{"title", &cf.Title}, {"section", &cf.Section}, {"body", &cf.Body}}
}

// checkDocsStyle reports prose in the title, section, and body that docs CI would reject.
// repo is the owner/name of the repository the changefile is in.
func checkDocsStyle(cf *changefile.Changefile, repo string) []error {
	var errs []error
	for _, field := range docsStyleFields(cf) {
		for n, line := range strings.Split(*field.text, "\n") {
			for _, problem := range docsStyleProblems(line) {
				errs = append(errs, fmt.Errorf("%s line %d: %w", field.name, n+1, problem))
			}
		}
	}
	return append(errs, checkTitleLinks(cf, repo)...)
}

// checkTitleLinks reports every link in the title.
func checkTitleLinks(cf *changefile.Changefile, repo string) []error {
	var errs []error
	for _, link := range titleLinkRegex.FindAllString(cf.Title, -1) {
		if number, ok := pullRequestNumber(linkURLRegex.FindString(link), repo); ok {
			errs = append(errs, fmt.Errorf("title links to pull request #%s; remove the link, since pr_url records the pull request", number))
			continue
		}
		errs = append(errs, fmt.Errorf("title contains the link %s; remove it, since titles can't contain links (move it into the body if readers need it)", link))
	}
	return errs
}

// pullRequestNumber returns the number of the pull request url points to, if it's one of repo's.
func pullRequestNumber(url, repo string) (string, bool) {
	if repo == "" {
		return "", false
	}
	m := regexp.MustCompile(`^https://github\.com/` + regexp.QuoteMeta(repo) + `/pull/([0-9]+)/?$`).FindStringSubmatch(url)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// docsStyleProblems describes everything docs CI would reject in one line.
func docsStyleProblems(line string) []error {
	var problems []error
	for _, q := range curlyQuoteRegex.FindAllString(line, -1) {
		straight := straightQuotes.Replace(q)
		problems = append(problems, fixableError{
			error: fmt.Errorf("replace the curly quote %s with a straight one (%s)", q, straight),
			fix:   func(source string) string { return strings.ReplaceAll(source, q, straight) },
		})
	}
	for _, m := range linkTextRegex.FindAllStringSubmatch(line, -1) {
		text := strings.TrimSpace(emphasisRegex.ReplaceAllString(m[1], ""))
		for _, generic := range genericLinkText {
			if strings.EqualFold(text, generic) {
				problems = append(problems, fmt.Errorf("link text %q is too generic; describe where the link goes", text))
			}
		}
	}
	for _, m := range imageRegex.FindAllString(line, -1) {
		problems = append(problems, fmt.Errorf("remove the image %s, since the docs changelog can't render images", m))
	}
	return problems
}
