package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cucumber/godog"
)

const (
	unixTags    = "~@web && ~@pending && ~@live"
	windowsTags = "~@web && ~@not-windows && ~@pending && ~@live"
)

var (
	shardedJobs = []string{"acceptance-windows", "acceptance-race-shard"}
	osConfigs   = []osConfig{
		{goos: "linux", tags: unixTags},
		{goos: "darwin", tags: unixTags},
		{goos: "windows", tags: windowsTags},
	}
	reJobHeader = regexp.MustCompile(`^  ([a-z0-9-]+):\s*$`)
	reShardRow  = regexp.MustCompile(`^\s*-\s*\{\s*shard:\s*(\d+),\s*run:\s*'([^']+)'\s*\}`)
)

type shard struct {
	name string
	alts [][]*regexp.Regexp
}

type osConfig struct {
	goos string
	tags string
}

type osInventory struct {
	goos      string
	topTests  []string
	scenarios []string
}

type splitState struct {
	s  string
	i  int
	cs int
	cp int
	a  []string
	b  [][]string
}

func main() {
	if len(os.Args) != 2 {
		fatalf("usage: shardguard <repo-root>")
	}
	bad, err := run(os.Args[1])
	if err != nil {
		fatalf("%v", err)
	}
	if len(bad) > 0 {
		for _, msg := range bad {
			fmt.Printf("::error::%s\n", msg)
		}
		os.Exit(1)
	}
}

func run(root string) ([]string, error) {
	if err := verifyAcceptanceTags(filepath.Join(root, "features", "acceptance_test.go")); err != nil {
		return nil, err
	}
	groups, err := loadShardGroups(filepath.Join(root, ".github", "workflows", "backend.yml"))
	if err != nil {
		return nil, err
	}
	inv, err := collectInventory(root)
	if err != nil {
		return nil, err
	}
	return checkAllJobs(groups, inv), nil
}

func verifyAcceptanceTags(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	src := string(raw)
	for _, want := range []string{windowsTags, unixTags} {
		if !strings.Contains(src, strconv.Quote(want)) {
			return fmt.Errorf("%s missing expected tag filter %q", path, want)
		}
	}
	return nil
}

func loadShardGroups(path string) (map[string][]shard, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	groups, err := parseShardGroups(string(raw))
	if err != nil {
		return nil, err
	}
	if err := requireMinShards(groups, path); err != nil {
		return nil, err
	}
	return groups, nil
}

func parseShardGroups(content string) (map[string][]shard, error) {
	groups := map[string][]shard{}
	var curJob string
	for _, line := range strings.Split(content, "\n") {
		if m := reJobHeader.FindStringSubmatch(line); m != nil {
			curJob = m[1]
			continue
		}
		if !slices.Contains(shardedJobs, curJob) {
			continue
		}
		if err := appendShardRow(groups, curJob, line); err != nil {
			return nil, err
		}
	}
	return groups, nil
}

func appendShardRow(groups map[string][]shard, job, line string) error {
	m := reShardRow.FindStringSubmatch(line)
	if m == nil {
		return nil
	}
	alts, err := parseFilter(m[2])
	if err != nil {
		return fmt.Errorf("%s shard %s (%q): %w", job, m[1], m[2], err)
	}
	groups[job] = append(groups[job], shard{name: m[1], alts: alts})
	return nil
}

func requireMinShards(groups map[string][]shard, path string) error {
	for _, want := range shardedJobs {
		if len(groups[want]) < 2 {
			return fmt.Errorf("found %d shards for %s in %s; want at least 2", len(groups[want]), want, path)
		}
	}
	return nil
}

func collectInventory(root string) ([]osInventory, error) {
	hostList, err := listTopTestsFromGoList(root)
	if err != nil {
		return nil, err
	}
	inv := make([]osInventory, 0, len(osConfigs))
	for _, cfg := range osConfigs {
		item, err := collectOSInventory(root, cfg, hostList)
		if err != nil {
			return nil, err
		}
		inv = append(inv, item)
	}
	return inv, nil
}

func collectOSInventory(root string, cfg osConfig, hostList []string) (osInventory, error) {
	tops, err := listTopTestsForOS(root, cfg.goos)
	if err != nil {
		return osInventory{}, fmt.Errorf("%s: %w", cfg.goos, err)
	}
	if err := validateTopTests(cfg.goos, tops, hostList); err != nil {
		return osInventory{}, err
	}
	scenarios, err := listScenarios(filepath.Join(root, "features"), cfg.tags)
	if err != nil {
		return osInventory{}, fmt.Errorf("%s scenarios: %w", cfg.goos, err)
	}
	return osInventory{goos: cfg.goos, topTests: tops, scenarios: scenarios}, nil
}

func validateTopTests(goos string, tops, hostList []string) error {
	if goos == runtime.GOOS && !slices.Equal(tops, hostList) {
		return fmt.Errorf("AST top-level tests (%v) differ from go test -list (%v) on %s", tops, hostList, goos)
	}
	if !slices.Contains(tops, "TestFeatures") {
		return fmt.Errorf("TestFeatures missing from ./features/... on %s", goos)
	}
	return nil
}

func checkAllJobs(groups map[string][]shard, inv []osInventory) []string {
	var bad []string
	for _, jobName := range shardedJobs {
		shards := groups[jobName]
		for _, item := range inv {
			bad = append(bad, checkJobForOS(jobName, shards, item)...)
		}
	}
	return bad
}

func checkJobForOS(jobName string, shards []shard, item osInventory) []string {
	topCounts := make([]int, len(shards))
	scCounts := make([]int, len(shards))
	var bad []string
	bad = append(bad, checkTopTests(jobName, item.goos, shards, item.topTests, topCounts)...)
	bad = append(bad, checkScenarios(jobName, item.goos, shards, item.scenarios, scCounts)...)
	bad = append(bad, checkNonEmptyShards(jobName, item.goos, shards, topCounts, scCounts)...)
	return bad
}

func checkTopTests(jobName, goos string, shards []shard, tests []string, counts []int) []string {
	var bad []string
	for _, name := range tests {
		if name == "TestFeatures" {
			bad = append(bad, checkWholeTestFeatures(jobName, goos, shards)...)
			continue
		}
		if msg := checkSingleTopTest(jobName, goos, shards, name, counts); msg != "" {
			bad = append(bad, msg)
		}
	}
	return bad
}

func checkWholeTestFeatures(jobName, goos string, shards []shard) []string {
	var bad []string
	for _, sh := range shards {
		if sh.matchesFull([]string{"TestFeatures"}) {
			bad = append(bad, fmt.Sprintf("%s[%s]: shard %s matches TestFeatures as a whole (would run all scenarios)", jobName, goos, sh.name))
		}
	}
	return bad
}

func checkSingleTopTest(jobName, goos string, shards []shard, name string, counts []int) string {
	var hits []string
	for i, sh := range shards {
		if hit := matchTopTestShard(sh, name, &counts[i]); hit != "" {
			hits = append(hits, hit)
		}
	}
	if len(hits) != 1 || strings.HasSuffix(hits[0], "(partial)") {
		return fmt.Sprintf("%s[%s]: top-level test %s matched shards %v; want exactly 1", jobName, goos, name, hits)
	}
	return ""
}

func matchTopTestShard(sh shard, name string, count *int) string {
	full, partial := sh.matches([]string{name})
	if full {
		*count++
		return sh.name
	}
	if partial {
		return sh.name + "(partial)"
	}
	return ""
}

func checkScenarios(jobName, goos string, shards []shard, scenarios []string, counts []int) []string {
	var bad []string
	for _, sub := range scenarios {
		if msg := checkSingleScenario(jobName, goos, shards, sub, counts); msg != "" {
			bad = append(bad, msg)
		}
	}
	return bad
}

func checkSingleScenario(jobName, goos string, shards []shard, sub string, counts []int) string {
	elem := strings.Split("TestFeatures/"+sub, "/")
	var hits []string
	for i, sh := range shards {
		if sh.matchesFull(elem) {
			hits = append(hits, sh.name)
			counts[i]++
		}
	}
	if len(hits) != 1 {
		return fmt.Sprintf("%s[%s]: scenario TestFeatures/%s matched shards %v; want exactly 1", jobName, goos, sub, hits)
	}
	return ""
}

func checkNonEmptyShards(jobName, goos string, shards []shard, topCounts, scCounts []int) []string {
	var bad []string
	for i, sh := range shards {
		fmt.Printf("%s[%s] shard %s: %d top-level tests, %d TestFeatures scenarios\n", jobName, goos, sh.name, topCounts[i], scCounts[i])
		if topCounts[i] == 0 && scCounts[i] == 0 {
			bad = append(bad, fmt.Sprintf("%s[%s]: shard %s matched nothing", jobName, goos, sh.name))
		}
	}
	return bad
}

func listTopTestsForOS(root, goos string) ([]string, error) {
	ctx := build.Default
	ctx.GOOS = goos
	ctx.GOARCH = "amd64"
	ctx.CgoEnabled = false
	ctx.BuildTags = []string{"acceptance"}

	featRoot := filepath.Join(root, "features")
	fset := token.NewFileSet()
	var tests []string
	err := filepath.WalkDir(featRoot, func(dir string, d fs.DirEntry, walkErr error) error {
		found, err := collectDirTests(&ctx, fset, featRoot, dir, d, walkErr)
		if err != nil {
			return err
		}
		tests = append(tests, found...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(tests)
	return slices.Compact(tests), nil
}

func collectDirTests(ctx *build.Context, fset *token.FileSet, featRoot, dir string, d fs.DirEntry, walkErr error) ([]string, error) {
	if walkErr != nil {
		return nil, walkErr
	}
	if !d.IsDir() {
		return nil, nil
	}
	if shouldSkipDir(featRoot, dir, d.Name()) {
		return nil, filepath.SkipDir
	}
	return collectPackageTests(ctx, fset, dir)
}

func shouldSkipDir(featRoot, dir, base string) bool {
	if dir == featRoot {
		return false
	}
	return strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") || base == "testdata"
}

func collectPackageTests(ctx *build.Context, fset *token.FileSet, dir string) ([]string, error) {
	pkg, err := ctx.ImportDir(dir, 0)
	if err != nil {
		var noGo *build.NoGoError
		if errors.As(err, &noGo) {
			return nil, nil
		}
		return nil, err
	}
	var tests []string
	for _, name := range slices.Concat(pkg.TestGoFiles, pkg.XTestGoFiles) {
		found, err := parseTestFile(fset, filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		tests = append(tests, found...)
	}
	return tests, nil
}

func parseTestFile(fset *token.FileSet, path string) ([]string, error) {
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	var tests []string
	for _, decl := range file.Decls {
		if name, ok := topTestName(decl); ok {
			tests = append(tests, name)
		}
	}
	return tests, nil
}

func topTestName(decl ast.Decl) (string, bool) {
	fd, ok := decl.(*ast.FuncDecl)
	if !ok || fd.Recv != nil {
		return "", false
	}
	// TestMain(m *testing.M) sets up the package; go test -list does not name it as a test.
	if fd.Name.Name == "TestMain" || !isTestName(fd.Name.Name) || !hasSingleParam(fd) {
		return "", false
	}
	return fd.Name.Name, true
}

func hasSingleParam(fd *ast.FuncDecl) bool {
	return fd.Type.Params != nil && len(fd.Type.Params.List) == 1
}

func isTestName(name string) bool {
	suffix, ok := strings.CutPrefix(name, "Test")
	if !ok {
		return false
	}
	if suffix == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(suffix)
	return !unicode.IsLower(r)
}

func parseFilter(s string) ([][]*regexp.Regexp, error) {
	rawAlts := splitRegexp(s)
	alts := make([][]*regexp.Regexp, 0, len(rawAlts))
	for _, segs := range rawAlts {
		res := make([]*regexp.Regexp, 0, len(segs))
		for _, pat := range segs {
			re, err := regexp.Compile(rewrite(pat))
			if err != nil {
				return nil, err
			}
			res = append(res, re)
		}
		alts = append(alts, res)
	}
	return alts, nil
}

// splitRegexp mirrors Go testing/match.go's alternation (|) and subtest (/) parser.
func splitRegexp(s string) [][]string {
	st := splitState{s: s}
	for st.i < len(st.s) {
		st.step()
	}
	st.a = append(st.a, st.s)
	return append(st.b, st.a)
}

func (st *splitState) step() {
	ch := st.s[st.i]
	if ch == '\\' {
		st.i += 2
		return
	}
	if st.updateNesting(ch) {
		st.i++
		return
	}
	if !st.trySplit(ch) {
		st.i++
	}
}

func (st *splitState) updateNesting(ch byte) bool {
	switch ch {
	case '[':
		st.cs++
	case ']':
		st.cs = max(0, st.cs-1)
	case '(':
		st.adjustParen(1)
	case ')':
		st.adjustParen(-1)
	default:
		return false
	}
	return true
}

func (st *splitState) adjustParen(delta int) {
	if st.cs == 0 {
		st.cp += delta
	}
}

func (st *splitState) trySplit(ch byte) bool {
	if st.cs != 0 || st.cp != 0 {
		return false
	}
	switch ch {
	case '/':
		st.cutSegment()
	case '|':
		st.cutSegment()
		st.b = append(st.b, st.a)
		st.a = nil
	default:
		return false
	}
	return true
}

func (st *splitState) cutSegment() {
	st.a = append(st.a, st.s[:st.i])
	st.s = st.s[st.i+1:]
	st.i = 0
}

func (s shard) matchesFull(elem []string) bool {
	full, _ := s.matches(elem)
	return full
}

func (s shard) matches(elem []string) (full, partial bool) {
	for _, segs := range s.alts {
		ok, p := matchSimple(segs, elem)
		if ok && !p {
			return true, false
		}
		if p {
			partial = true
		}
	}
	return false, partial
}

func matchSimple(segs []*regexp.Regexp, elem []string) (ok, partial bool) {
	for i, s := range elem {
		if i >= len(segs) {
			break
		}
		if !segs[i].MatchString(s) {
			return false, false
		}
	}
	return true, len(elem) < len(segs)
}

func rewrite(s string) string {
	var b []byte
	for _, r := range s {
		switch {
		case isSpace(r):
			b = append(b, '_')
		case !strconv.IsPrint(r):
			q := strconv.QuoteRune(r)
			b = append(b, q[1:len(q)-1]...)
		default:
			b = append(b, string(r)...)
		}
	}
	return string(b)
}

func isSpace(r rune) bool {
	if r < 0x2000 {
		return isLowSpace(r)
	}
	return r <= 0x200a || isHighSpace(r)
}

func isLowSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x85, 0xA0, 0x1680:
		return true
	}
	return false
}

func isHighSpace(r rune) bool {
	switch r {
	case 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return false
}

func listTopTestsFromGoList(root string) ([]string, error) {
	cmd := exec.Command("go", "test", "-tags", "acceptance", "-list", ".", "./features/...")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("go test -list: %w\n%s", err, out)
	}
	var tests []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Test") && !strings.ContainsAny(line, " \t") {
			tests = append(tests, line)
		}
	}
	slices.Sort(tests)
	return slices.Compact(tests), nil
}

func listScenarios(featuresDir, tags string) ([]string, error) {
	ts := godog.TestSuite{
		Options: &godog.Options{
			Paths: []string{featuresDir},
			Tags:  tags,
		},
	}
	feats, err := ts.RetrieveFeatures()
	if err != nil {
		return nil, err
	}
	seen := map[string]int{}
	var out []string
	for _, ft := range feats {
		for _, p := range ft.Pickles {
			rw := rewrite(p.Name)
			n := seen[rw]
			seen[rw] = n + 1
			sub := rw
			if n > 0 {
				sub = fmt.Sprintf("%s#%02d", rw, n)
			}
			out = append(out, sub)
		}
	}
	return out, nil
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "::error::"+format+"\n", args...)
	os.Exit(1)
}
