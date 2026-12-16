package changelog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/afero"

	"github.com/stripe/hark/changefile"
	"github.com/stripe/hark/releases"
)

// the title written when the author gave nothing to use as one. Deliberately fails [Validate] so all of our changes are well-named.
const placeholderTitle = changefile.FixmeSlug + ": describe this change"

// bodyTemplate prompts the author for the detail that goes under their changelog bullet.
//
// It has to be entirely an HTML comment so it's removed during render.
const bodyTemplate = `<!--
If you need to add more detail beyond what your changefile title conveys, put it here! This section is optional- sometimes, the PR title & link are enough.
Anything in this file will be added below the root bullet holding your PR link & changefile's title.
Content can be a markdown list or arbitrary prose.
The header of semver-major changes will get a ⚠️ prepended, so use it sparingly (unless there are _specific_ lines you need to call out).
Either way, be specific and remember to focus on user-facing impact (which may only be a small subset of the work you did).
See: https://github.com/stripe/hark#writing-a-great-changelog
Some examples:
- resolves errors when calling "client.v1.flux_capacitor.create()" with a stripe_account param
- adjusts imports, resulting in 23 percent faster build times -->`

// Options for seeding new changefiles
type NewOptions struct {
	// the short phrase in the filename, used for uniqueness and searchability. The default fails in [Validate] so it's replaced with something good.
	Slug string
	// The date in the changefile name, as YYYY-MM-DD. Defaults to today.
	Date string
	// used by the auto PRs because they write the diff to disk before use
	BodyPath string
	// who to attribute the change to. Defaults to the current user. Automation should pass it explicitly, since $USER isn't useful in CI
	User string
	PRs  PullRequestFinder
	// Function to determine the current user. Defaults to returning $USER, but can be overridden for tests.
	LookupUser func() string
}

func (n NewOptions) withDefaults() NewOptions {
	if n.PRs == nil {
		n.PRs = ghFinder{}
	}
	if n.LookupUser == nil {
		n.LookupUser = func() string { return os.Getenv("USER") }
	}
	return n
}

// creates a changefile from draft, returning the path it was written to.
// It tries to pre-populate as much as it can. Anything it provided a validation-failing default for it will warn the user about.
//
// The default changefile purposefully doesn't pass validation and is meant as a starting point.
func New(ctx context.Context, opts Options, draft changefile.Changefile, newOpts NewOptions) (string, error) {
	opts = opts.withDefaults()
	newOpts = newOpts.withDefaults()

	if newOpts.Slug != "" {
		if err := changefile.ValidateSlug(newOpts.Slug); err != nil {
			return "", err
		}
	}
	// Both the changefile and the migration guide are written under .hark/, so a link there
	// could put them outside the repo.
	if err := rejectSymlinks(opts); err != nil {
		return "", err
	}

	// Only call out to `gh` if it could fill in information we don't already have
	if draft.Title == "" || draft.PRUrl == "" {
		pr, lookupErr := newOpts.PRs.CurrentPR(ctx)
		if lookupErr != nil {
			// Not fatal: the changefile can be written before the PR exists.
			if _, err := fmt.Fprintf(opts.Out, "could not find a pull request (%v); continuing without one\n", lookupErr); err != nil {
				return "", err
			}
		}
		if pr != nil {
			seedFromPR(&draft, pr)
		}
	}

	var defaulted struct{ slug, title, user bool }

	// Set the user from explicit arg or current user-getter function (falling back to an acceptable default)
	user := newOpts.User
	if user == "" {
		user = newOpts.LookupUser()
	}
	if user == "" {
		user, defaulted.user = changefile.UnknownUser, true
	}

	if newOpts.BodyPath != "" && draft.Body == "" {
		data, err := afero.ReadFile(opts.Fs, newOpts.BodyPath)
		if err != nil {
			return "", fmt.Errorf("reading %s: %w", newOpts.BodyPath, err)
		}
		draft.Body = strings.TrimSpace(string(data))
	}

	// A body the author (or automation) already supplied is the explanation, so the prompt
	// would only be in the way. It's seeded when there's nothing to describe the change yet.
	if draft.Body == "" {
		draft.Body = bodyTemplate
	}

	if draft.Title == "" {
		draft.Title, defaulted.title = placeholderTitle, true
	}
	slug := newOpts.Slug
	if slug == "" {
		slug, defaulted.slug = changefile.FixmeSlug, true
	}
	dir := opts.changesDir()
	if err := opts.Fs.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("creating %s: %w", dir, err)
	}

	date := newOpts.Date
	if date == "" {
		date = opts.today()
	}
	path, err := newPath(opts, dir, date, user, slug)
	if err != nil {
		return "", err
	}

	if err := draft.WriteFile(opts.Fs, path); err != nil {
		return "", err
	}

	if _, err := fmt.Fprintf(opts.Out, "wrote %s\n", path); err != nil {
		return "", err
	}

	// A breaking change fails the require-migration-guide check until a guide is touched,
	// so point the author at the one this change belongs in.
	var guide string
	if draft.Level() == changefile.SemverLevelMajor {
		if guide, err = seedGuideForMajorChange(opts); err != nil {
			// Not fatal: the changefile is already written.
			if _, err := fmt.Fprintf(opts.Out, "warning: could not seed a migration guide (%v)\n", err); err != nil {
				return "", err
			}
		}
	}

	// Every default that stood in for something only the author can supply, said while
	// they are still looking at the terminal rather than left for CI to raise.
	var todo []string
	if defaulted.slug {
		todo = append(todo, fmt.Sprintf("rename it to replace %s with a few words describing the change", changefile.FixmeSlug))
	}
	if defaulted.title {
		todo = append(todo, "replace the title, which is the changelog bullet readers will see")
	}
	if defaulted.user {
		todo = append(todo, fmt.Sprintf("put your username in place of %q, since $USER was empty", changefile.UnknownUser))
	}

	if guide != "" {
		todo = append(todo, fmt.Sprintf("explain how to upgrade past this breaking change in %s", guide))
	}

	for _, note := range todo {
		if _, err := fmt.Fprintf(opts.Out, "  - %s\n", note); err != nil {
			return "", err
		}
	}
	return path, nil
}

const migrationGuideTemplate = `# Migration guide for v%d

v%d of the SDK bumps the API version to ` + "`TKTK`" + `. See the API changelog for more information: TKTK

<!-- This is the migration guide for the next major version!
If you're making breaking changes, add a new h2 header with a nice title and write a detailed guide to help users upgrade.
You will almost certainly need before/after code examples and information about which users this change affects.
See: https://github.com/stripe/hark#writing-a-great-migration-guide
-->
`

// seedGuideForMajorChange makes sure the guide for the major after the latest GA release
// exists, returning its path. It returns "" without error for repos that aren't SDKs and
// repos with no GA release (including beta and private preview release files), since
// there's no major to name a guide for.
func seedGuideForMajorChange(opts Options) (string, error) {
	releaseFile, err := releases.ReadFile(opts.Fs, opts.releasesPath())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	// non-SDKs don't have the same migration guide setup
	if !releaseFile.IsSDK() {
		return "", nil
	}

	latest := releaseFile.Latest(releases.ChannelGA)
	if latest == nil {
		return "", nil
	}

	major, _ := releases.Major(latest.Version)
	next := major + 1
	path := opts.migrationGuidePath(next)

	exists, err := afero.Exists(opts.Fs, path)
	if err != nil {
		return "", fmt.Errorf("checking %s: %w", path, err)
	}
	if exists {
		return path, nil
	}

	dir := opts.migrationGuidesDir()
	if err := opts.Fs.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("creating %s: %w", dir, err)
	}
	guide := fmt.Sprintf(migrationGuideTemplate, next, next)
	if err := afero.WriteFile(opts.Fs, path, []byte(guide), 0644); err != nil {
		return "", fmt.Errorf("writing %s: %w", path, err)
	}

	_, err = fmt.Fprintf(opts.Out, "seeded %s\n", path)
	return path, err
}

// supplement `draft` with data from a `pr`
func seedFromPR(draft *changefile.Changefile, pr *PullRequest) {
	if draft.Title == "" {
		draft.Title = pr.Title
	}
	if draft.PRUrl == "" {
		draft.PRUrl = pr.URL
	}
	if len(draft.JiraTicketsClosed) == 0 {
		draft.JiraTicketsClosed = pr.JiraTags
	}
}

// builds the path for a new changefile given its component parts. errors if there's a file there already
func newPath(opts Options, dir, date, user, slug string) (string, error) {
	name := changefile.Name(date, user, slug)
	path := filepath.Join(dir, name)
	if filepath.Base(path) != name {
		return "", fmt.Errorf("changefile name must not contain path separators")
	}

	exists, err := afero.Exists(opts.Fs, path)
	if err != nil {
		return "", fmt.Errorf("checking %s: %w", path, err)
	}
	if exists {
		return "", fmt.Errorf("%s already exists; pass a different slug, or edit that file", path)
	}

	return path, nil
}
