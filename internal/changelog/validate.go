package changelog

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/spf13/afero"

	"github.com/stripe/hark/changefile"
	"github.com/stripe/hark/releases"
)

// fileReport is everything wrong with one changefile.
type fileReport struct {
	Path     string
	Errors   []error
	Warnings []error
}

const versionFormatHint = "expected major.minor.patch, optionally followed by an alpha or beta suffix"

const dateFormatHint = "expected an ISO date, like 2026-01-22"

var repositoryRegex = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)

// validates the holistic state of a repo, reporting everything that's wrong rather than the
// first thing. Each check has a check*/validate* function below:
//
//   - symbolic links: nothing under .hark/, nor the changelog, is one. This runs first, and
//     if it finds any, it stops before reading anything else
//   - changefiles: the shape of the filename, that the frontmatter parses, that the fields are
//     well-formed, and that a pr_url or resolved issue points at this repo
//   - `released_in_version`: it's a valid version and the releases file has a record for it
//   - docs style: titles, sections, and bodies pass the Vale rules the Stripe docs changelog
//     enforces (straight quotes, no generic link text, no images)
//   - docs slugs: changefiles released against the same pinned API version have distinct slugs,
//     so their Stripe docs changelog URLs don't collide
//   - intros: the name is one a release could match, so the file won't be silently ignored
//   - the releases file: its metadata, that every release is a valid version and date in the file's channel, and that the entries are unique and in order
func Validate(ctx context.Context, opts Options, validateOpts ValidateOptions) error {
	_, _, err := validate(ctx, opts, validateOpts)
	return err
}

// Options for validating
type ValidateOptions struct {
	// rewrite changefiles to repair the problems validation reports as fixable (see
	// [fixableError]), then report what's left
	Fix bool
}

// validate powers the public [Validate] and returns all of the validated changefiles, along
// with the releases file it checked them against
func validate(ctx context.Context, opts Options, validateOpts ValidateOptions) ([]changefile.ReadResult, *releases.File, error) {
	opts = opts.withDefaults()

	// Links are checked before anything else, and alone, because every later check reads
	// through them
	if err := rejectSymlinks(opts); err != nil {
		return nil, nil, err
	}

	// read every changefile, keeping each one's outcome rather than stopping at the
	// first that will not parse
	changefiles, err := changefile.ReadAll(ctx, opts.Fs, opts.changesDir(), opts.ReadOptions)
	if err != nil {
		return nil, nil, err
	}
	if len(changefiles) == 0 {
		if _, err := fmt.Fprintf(opts.Out, "no changefiles found in %s\n", opts.changesDir()); err != nil {
			return nil, nil, err
		}
	}
	releasesFile, err := releases.ReadFile(opts.Fs, opts.releasesPath())
	if err != nil {
		return nil, nil, err
	}

	// generate reports
	changefileReports := validateChangefiles(changefiles, releasesFile)
	if validateOpts.Fix {
		fixedAny, err := fixChangefiles(opts, changefiles, changefileReports)
		if err != nil {
			return nil, nil, err
		}
		if fixedAny {
			changefileReports = validateChangefiles(changefiles, releasesFile)
		}
	}
	introReports, err := checkIntros(opts)
	if err != nil {
		return nil, nil, err
	}
	metadataReports := checkMetadata(releasesFile)

	// print details of issues
	numBadChangefiles, err := printReports(opts, changefileReports)
	if err != nil {
		return nil, nil, err
	}
	numBadIntros, err := printReports(opts, introReports)
	if err != nil {
		return nil, nil, err
	}
	numBadMetadata, err := printReports(opts, metadataReports)
	if err != nil {
		return nil, nil, err
	}

	// summarize and error out if we found anything
	var errs []error
	if numBadChangefiles > 0 {
		errs = append(errs, fmt.Errorf("%d/%d changefiles are invalid", numBadChangefiles, len(changefiles)))
	}
	if numBadIntros > 0 {
		errs = append(errs, fmt.Errorf("%d/%d intros are invalid", numBadIntros, len(introReports)))
	}
	if numBadMetadata > 0 {
		errs = append(errs, fmt.Errorf("%s has invalid metadata", releasesFile.SourcePath))
	}
	if len(errs) > 0 {
		// with --fix, anything still fixable is something --fix couldn't do
		if !validateOpts.Fix {
			if err := suggestFix(opts, changefileReports, introReports, metadataReports); err != nil {
				return nil, nil, err
			}
		}
		return nil, nil, errors.Join(errs...)
	}

	// return successfully
	_, err = fmt.Fprintf(opts.Out, "validated %d changefiles\n", len(changefiles))
	return changefiles, releasesFile, err
}

// fixableError is a problem `hark validate --fix` repairs. fix rewrites a changefile's source
// to repair it
type fixableError struct {
	error
	fix func(source string) string
}

// fixFor returns the fix for err, if it's fixable.
func fixFor(err error) (func(string) string, bool) {
	if f, ok := errors.AsType[fixableError](err); ok {
		return f.fix, true
	}
	return nil, false
}

func isFixable(err error) bool {
	_, ok := fixFor(err)
	return ok
}

// fixChangefiles applies the fixes for every fixable problem in reports (which line up with
// changefiles) to the changefiles' sources, rewriting each one in place and updating its entry in
// changefiles. A changefile whose fixed source no longer parses, like a curly quote straightened
// inside a quoted YAML value, is left alone. It reports whether it rewrote anything.
func fixChangefiles(opts Options, changefiles []changefile.ReadResult, reports []fileReport) (fixedAny bool, err error) {
	for i, report := range reports {
		var fixes []func(string) string
		for _, err := range report.Errors {
			if fix, ok := fixFor(err); ok {
				fixes = append(fixes, fix)
			}
		}
		if len(fixes) == 0 {
			continue
		}

		path := changefiles[i].Path
		source, err := afero.ReadFile(opts.Fs, path)
		if err != nil {
			return false, err
		}
		fixed := string(source)
		for _, fix := range fixes {
			fixed = fix(fixed)
		}

		cf, parseErr := changefile.Parse([]byte(fixed))
		message := "fixed %s\n"
		if parseErr != nil {
			message = "couldn't fix %s; fix it by hand\n"
		} else {
			if err := afero.WriteFile(opts.Fs, path, []byte(fixed), 0644); err != nil {
				return false, fmt.Errorf("writing %s: %w", path, err)
			}
			cf.SourcePath = changefiles[i].Changefile.SourcePath
			changefiles[i].Changefile = cf
			fixedAny = true
		}
		if _, err := fmt.Fprintf(opts.Out, message, path); err != nil {
			return false, err
		}
	}
	return fixedAny, nil
}

// points at `hark validate --fix` when it would repair some of the reported problems.
func suggestFix(opts Options, reportGroups ...[]fileReport) error {
	var total, fixable int
	for _, reports := range reportGroups {
		for _, r := range reports {
			total += len(r.Errors)
			for _, e := range r.Errors {
				if isFixable(e) {
					fixable++
				}
			}
		}
	}
	if fixable == 0 {
		return nil
	}
	_, err := fmt.Fprintf(opts.Out, "running `hark validate --fix` would fix %d/%d of these problems\n", fixable, total)
	return err
}

// printReports writes every report that had an error or warning, returning the number that had
// an error.
func printReports(opts Options, reports []fileReport) (int, error) {
	var found int

	for _, r := range reports {
		if len(r.Errors) == 0 && len(r.Warnings) == 0 {
			continue
		}
		if len(r.Errors) > 0 {
			found++
		}

		if _, err := fmt.Fprintf(opts.Out, "\n%s\n", r.Path); err != nil {
			return 0, err
		}
		for _, e := range r.Errors {
			if _, err := fmt.Fprintf(opts.Out, "  - %s\n", e); err != nil {
				return 0, err
			}
		}
		for _, w := range r.Warnings {
			if _, err := fmt.Fprintf(opts.Out, "  - warning: %s\n", w); err != nil {
				return 0, err
			}
		}
	}

	return found, nil
}

func firstFew(versions []string) string {
	if len(versions) > 3 {
		versions = versions[:3]
	}
	return strings.Join(versions, ", ")
}

// checks the values in the top-level `metadata` property, that every release is a
// version hark can read, and that all of them match an SDK's channel
func checkMetadata(releasesFile *releases.File) []fileReport {
	if releasesFile == nil {
		return nil
	}

	var errs []error
	language := releasesFile.Metadata.Language
	repo := releasesFile.Metadata.Repository
	channel := releasesFile.Metadata.Channel
	// only SDKs release on channels; other repos can release any valid version
	channelKnown := releasesFile.IsSDK() && slices.Contains(releases.Channels, channel)

	switch {
	case language == "" && repo == "":
		errs = append(errs, errors.New("exactly one of metadata.language or metadata.repository is required, but both are missing"))
	case language != "" && repo != "":
		errs = append(errs, errors.New("exactly one of metadata.language or metadata.repository is required, but both are present"))
	case releasesFile.IsSDK():
		if !slices.Contains(sdkLanguages, language) {
			errs = append(errs, fmt.Errorf("metadata.language %q is not one of: %s",
				language, strings.Join(sdkLanguages, ", ")))
		}
		switch {
		case channel == "":
			errs = append(errs, errors.New("metadata.channel is required, but missing"))
		case !channelKnown:
			errs = append(errs, fmt.Errorf("metadata.channel %q is not one of: %s",
				channel, strings.Join(releases.Channels, ", ")))
		}
	default: // another repository
		if !repositoryRegex.MatchString(repo) {
			errs = append(errs, fmt.Errorf("metadata.repository %q is not formatted as owner/name", repo))
		}
		// TODO: drop the "ga" exception soon. Repositories used to require a channel, and
		// sdk-codegen's two releases.json files still set it.
		if channel != "" && channel != releases.ChannelGA {
			errs = append(errs, errors.New("metadata.channel is only for SDKs (metadata.language)"))
		}
	}

	// check each release's version for validity and that it's in the right channel
	var unreadable, wrongChannel, badDates []string
	for _, release := range releasesFile.Releases {
		versionChannel, ok := releases.Channel(release.Version)
		switch {
		case !ok:
			unreadable = append(unreadable, release.Version)
		case channelKnown && versionChannel != channel:
			wrongChannel = append(wrongChannel, release.Version)
		}

		if release.ReleasedOn != "" {
			if _, err := time.Parse(changefile.DateFormat, release.ReleasedOn); err != nil {
				badDates = append(badDates, fmt.Sprintf("%s (%q)", release.Version, release.ReleasedOn))
			}
		}
	}

	total := len(releasesFile.Releases)
	if len(unreadable) > 0 {
		errs = append(errs, fmt.Errorf("%d/%d releases are not valid versions (including %s)",
			len(unreadable), total, firstFew(unreadable)))
	}
	if len(wrongChannel) > 0 {
		errs = append(errs, fmt.Errorf("metadata.channel is %q but %d/%d releases belong to a different channel (including %s)",
			channel, len(wrongChannel), total, firstFew(wrongChannel)))
	}
	if len(badDates) > 0 {
		errs = append(errs, fmt.Errorf("%d/%d releases have a released_on that is not a date, %s (including %s)",
			len(badDates), total, dateFormatHint, firstFew(badDates)))
	}

	if before, after, unsorted := releasesFile.Unsorted(); unsorted {
		errs = append(errs, fmt.Errorf("releases are out of order: %s (%s) should not come before %s (%s); newest date first, ties by highest version",
			before.Version, before.ReleasedOn, after.Version, after.ReleasedOn))
	}

	if a, b, duplicate := releasesFile.FirstDuplicate(); duplicate {
		errs = append(errs, fmt.Errorf("%s (%s) and %s (%s) have the same version string. Version strings should be unique",
			a.Version, a.ReleasedOn, b.Version, b.ReleasedOn))
	}

	if len(errs) == 0 {
		return nil
	}
	return []fileReport{{Path: releasesFile.SourcePath, Errors: errs}}
}

// prints every symbolic link [checkSymlinks] finds, and errors if there are any. Anything
// that reads from the hark layout has to call this before its first read.
func rejectSymlinks(opts Options) error {
	reports, err := checkSymlinks(opts)
	if err != nil {
		return err
	}
	numLinks, err := printReports(opts, reports)
	if err != nil {
		return err
	}
	if numLinks > 0 {
		return fmt.Errorf("%d files are symbolic links, which are disallowed", numLinks)
	}
	return nil
}

// reports every symbolic link under .hark/, plus the changelog if it is one. Following one
// would let a pull request point hark at a file outside the repo, to publish it in the
// changelog or overwrite it.
func checkSymlinks(opts Options) ([]fileReport, error) {
	var reports []fileReport
	report := func(path string) {
		reports = append(reports, fileReport{
			Path:   path,
			Errors: []error{errors.New("is a symbolic link; commit a regular file instead")},
		})
	}

	// Walk uses lstat, so a linked directory (including .hark itself) is reported instead
	// of descended into
	harkDir := filepath.Join(opts.Root, HarkDir)
	err := afero.Walk(opts.Fs, harkDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil // a missing .hark is reported by the checks that need it
			}
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			report(path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", harkDir, err)
	}

	path := opts.changelogPath()
	info, err := lstat(opts.Fs, path)
	switch {
	case os.IsNotExist(err):
		// build creates it
	case err != nil:
		return nil, fmt.Errorf("reading %s: %w", path, err)
	case info.Mode()&os.ModeSymlink != 0:
		report(path)
	}

	return reports, nil
}

// lstat describes path itself, not what it links to, on filesystems that have links.
func lstat(fs afero.Fs, path string) (os.FileInfo, error) {
	if l, ok := fs.(afero.Lstater); ok {
		info, _, err := l.LstatIfPossible(path)
		return info, err
	}
	return fs.Stat(path)
}

// looks for intros that will never be rendered because their name does not follow the `intro-1.2.3.md`.
// It allows for intros without a corresponding entry in the releases file so we can pre-write intros.
func checkIntros(opts Options) ([]fileReport, error) {
	entries, err := afero.ReadDir(opts.Fs, opts.introsDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil // no intros is an acceptable state
		}
		return nil, fmt.Errorf("reading %s: %w", opts.introsDir(), err)
	}

	var reports []fileReport
	for _, e := range entries {
		if e.IsDir() {
			continue
		}

		report := fileReport{Path: filepath.Join(opts.introsDir(), e.Name())}
		if _, ok := IntroVersion(e.Name()); !ok {
			report.Errors = []error{
				fmt.Errorf("name should look like %s, so this file is ignored", IntroName("1.2.3")),
			}
		}
		reports = append(reports, report)
	}

	return reports, nil
}

// returns one [fileReport] per changefile, in sorted path order.
func validateChangefiles(results []changefile.ReadResult, releasesFile *releases.File) []fileReport {
	// Go has no `[].map(...)`, so here we are
	reports := make([]fileReport, len(results))
	for i, r := range results {
		reports[i] = validateChangefile(r, releasesFile)
	}
	// only SDK changefiles are imported into docs, so they're the only ones that need collision checks
	if releasesFile == nil || !releasesFile.IsSDK() {
		return reports
	}

	// Unreleased changefiles all ship in the next release, so they'll share a pinned API version
	for i, c := range slugCollisions(results, releasesFile, unreleasedPin) {
		reports[i].Errors = append(reports[i].Errors, c.err(results))
	}

	// The next release usually keeps the latest pinned API version, but it might not, so a collision here is only a warning
	if len(releasesFile.Releases) > 0 {
		latest := releasesFile.Releases[0].PinnedAPIVersion
		for i, c := range pendingCollisions(results, releasesFile, latest) {
			reports[i].Warnings = append(reports[i].Warnings, fmt.Errorf(
				"slug %q is also used by %s, which were released against API version %s; if the next release keeps that API version, give them distinct slugs, since the docs changelog builds its URLs from the slug and API version",
				c.slug, names(results, c.others), latest))
		}
	}
	return reports
}

// unreleasedPin is the "pinned API version" that [slugCollisions] uses for unreleased changefiles
const unreleasedPin = "unreleased"

// slugCollision is a changefile whose docs changelog URL another changefile would also get.
type slugCollision struct {
	slug   string
	pin    string
	others []int // indexes into the results, in order
}

func (c slugCollision) err(results []changefile.ReadResult) error {
	if c.pin == unreleasedPin {
		return fmt.Errorf(
			"slug %q is also used by %s, and they're all unreleased, so they'll ship against the same API version; give them distinct slugs, since the docs changelog builds its URLs from the slug and API version",
			c.slug, names(results, c.others))
	}
	return fmt.Errorf(
		"slug %q is also used by %s, and both are released against API version %s; give them distinct slugs, since the docs changelog builds its URLs from the slug and API version",
		c.slug, names(results, c.others), c.pin)
}

// slugCollisions finds changefiles whose slugs would give two hosted changelog entries the same
// URL, keyed by index in results. Docs builds an entry's URL from its release's pinned API version
// and the changefile's slug. Unreleased changefiles are treated as released against pendingPin.
//
// Same-day GA and preview API versions also share a URL, but their changefiles live on different
// branches, so only the docs importer can catch those.
func slugCollisions(results []changefile.ReadResult, releasesFile *releases.File, pendingPin string) map[int]slugCollision {
	type docsKey struct{ pin, slug string }
	groups := map[docsKey][]int{}
	for i, r := range results {
		// docs skips API changes, since the API changelog already covers them
		if r.Err != nil || r.Changefile.IsStripeAPIChange {
			continue
		}
		pin := pendingPin
		if v := r.Changefile.ReleasedInVersion; v != "" {
			release := releasesFile.Find(v)
			if release == nil {
				continue
			}
			pin = release.PinnedAPIVersion
		}
		// docs skips changefiles without a pinned API version
		if pin == "" {
			continue
		}
		parts := strings.SplitN(strings.TrimSuffix(filepath.Base(r.Path), changefile.Extension), changefile.NameSep, 3)
		if len(parts) < 3 {
			continue
		}
		key := docsKey{pin: pin, slug: strings.ToLower(parts[2])}
		groups[key] = append(groups[key], i)
	}

	collisions := map[int]slugCollision{}
	for key, group := range groups {
		if len(group) < 2 {
			continue
		}
		for _, i := range group {
			c := slugCollision{slug: key.slug, pin: key.pin}
			for _, j := range group {
				if j != i {
					c.others = append(c.others, j)
				}
			}
			collisions[i] = c
		}
	}
	return collisions
}

// pendingCollisions is the part of [slugCollisions] where an unreleased changefile, released
// against pin, would collide with released ones. Its others are only the released changefiles.
func pendingCollisions(results []changefile.ReadResult, releasesFile *releases.File, pin string) map[int]slugCollision {
	pending := map[int]slugCollision{}
	if pin == "" {
		return pending
	}
	for i, c := range slugCollisions(results, releasesFile, pin) {
		if results[i].Changefile.ReleasedInVersion != "" {
			continue
		}
		var released []int
		for _, j := range c.others {
			if results[j].Changefile.ReleasedInVersion != "" {
				released = append(released, j)
			}
		}
		if len(released) > 0 {
			c.others = released
			pending[i] = c
		}
	}
	return pending
}

// names lists the changefiles at indexes, by filename.
func names(results []changefile.ReadResult, indexes []int) string {
	names := make([]string, len(indexes))
	for n, i := range indexes {
		names[n] = filepath.Base(results[i].Path)
	}
	return strings.Join(names, ", ")
}

// validateChangefile collects everything wrong with one changefile. If a file can't be parsed, that's the only error reported (since we can't determine anything else)
func validateChangefile(result changefile.ReadResult, releasesFile *releases.File) fileReport {
	errs := changefile.ValidateName(result.Path)

	if result.Err != nil {
		return fileReport{Path: result.Path, Errors: append(errs, result.Err)}
	}
	cf := result.Changefile

	errs = append(errs, cf.Validate()...)

	// Checked before looking it up, so a misspelled version is reported as one rather
	// than as a release nobody has recorded -- which is true, but sends you to the
	// wrong file to fix it.
	switch {
	case cf.ReleasedInVersion == "":
		// nothing to check: the change has not shipped yet
	case !releases.IsVersionValid(cf.ReleasedInVersion):
		errs = append(errs, fmt.Errorf("released_in_version %q is not a valid version: %s",
			cf.ReleasedInVersion, versionFormatHint))
	case releasesFile != nil && releasesFile.Find(cf.ReleasedInVersion) == nil:
		errs = append(errs, fmt.Errorf("released_in_version %q is not in %s",
			cf.ReleasedInVersion, releasesFile.SourcePath))
	}

	errs = append(errs, checkLinks(cf, releasesFile)...)
	// only SDK changefiles are imported into docs
	if releasesFile != nil && releasesFile.IsSDK() {
		errs = append(errs, checkDocsStyle(cf, repository(releasesFile.Metadata))...)
	}

	return fileReport{Path: result.Path, Errors: errs}
}

// a link-valued frontmatter field, named the way the frontmatter names it so an error
// points at the line to fix.
type link struct {
	field string
	url   string
}

func changefileLinks(cf *changefile.Changefile) []link {
	var links []link
	if cf.PRUrl != "" {
		links = append(links, link{"pr_url", cf.PRUrl})
	}
	for i, issue := range cf.GithubIssuesResolved {
		links = append(links, link{fmt.Sprintf("github_issues_resolved[%d]", i), issue})
	}
	return links
}

// reports metadata that names a GitHub pr/issue outside this repo.
func checkLinks(cf *changefile.Changefile, releasesFile *releases.File) []error {
	if releasesFile == nil {
		return nil
	}
	repo := repository(releasesFile.Metadata)
	if repo == "" {
		return nil
	}

	var errs []error
	for _, l := range changefileLinks(cf) {
		u, err := url.ParseRequestURI(l.url)
		if err != nil {
			continue // not a URL at all, which is enforced elsewhere. ignore here
		}

		cited, ok := githubRepo(u)
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("%s is not a github.com URL naming a repository", l.field))
		case cited != repo:
			errs = append(errs, fmt.Errorf("%s names %s, but this repo is %s", l.field, cited, repo))
		}
	}
	return errs
}

// githubRepo is the "owner/name" a GitHub URL points at.
func githubRepo(u *url.URL) (string, bool) {
	if u.Host != "github.com" {
		return "", false
	}

	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	return parts[0] + "/" + parts[1], true
}
