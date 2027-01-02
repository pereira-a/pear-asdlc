package worktree

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/pereira-a/pear-asdlc/cli/internal/git"
	"github.com/pereira-a/pear-asdlc/cli/internal/proc"
)

// maxCopyNames is the most names pear gives to one cp call.
const maxCopyNames = 200

// entryKind is the kind of one path of the source tree.
type entryKind uint8

const (
	kindFile entryKind = iota
	kindDir
	kindSymlink
)

// treeNode is one path of a file tree. Children is set only for folders.
type treeNode struct {
	kind     entryKind
	children map[string]*treeNode
}

// newTree returns an empty folder node.
func newTree() *treeNode {
	return &treeNode{kind: kindDir, children: map[string]*treeNode{}}
}

// add inserts a path into the tree and returns its node. Missing parents are
// folders.
func (n *treeNode) add(rel string, kind entryKind) *treeNode {
	parts := strings.Split(rel, "/")
	cur := n
	for _, part := range parts[:len(parts)-1] {
		child := cur.children[part]
		if child == nil || child.kind != kindDir {
			child = newTree()
			cur.children[part] = child
		}
		cur = child
	}
	last := parts[len(parts)-1]
	child := cur.children[last]
	if child == nil {
		child = &treeNode{kind: kind}
		if kind == kindDir {
			child.children = map[string]*treeNode{}
		}
		cur.children[last] = child
		return child
	}
	if kind == kindDir && child.kind != kindDir {
		child.kind = kindDir
		child.children = map[string]*treeNode{}
	} else if kind != kindDir {
		child.kind = kind
	}
	return child
}

// lookup returns the node at rel.
func (n *treeNode) lookup(rel string) (*treeNode, bool) {
	if n == nil || rel == "" || rel == "." {
		return n, n != nil
	}
	cur := n
	for part := range strings.SplitSeq(rel, "/") {
		if cur == nil || cur.kind != kindDir {
			return nil, false
		}
		cur = cur.children[part]
		if cur == nil {
			return nil, false
		}
	}
	return cur, true
}

// ignoreEntry is one ignored path from git, with its folder marker removed.
type ignoreEntry struct {
	path string
	dir  bool
}

// normaliseEntries cleans the paths from git and drops an entry that is at or
// below another entry. The result is sorted.
func normaliseEntries(raw []string) []ignoreEntry {
	all := make([]ignoreEntry, 0, len(raw))
	for _, item := range raw {
		dir := strings.HasSuffix(item, "/")
		clean := path.Clean(strings.TrimSuffix(item, "/"))
		if clean == "." || clean == "" || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			continue
		}
		all = append(all, ignoreEntry{path: clean, dir: dir})
	}
	slices.SortFunc(all, func(a, b ignoreEntry) int {
		if c := strings.Compare(a.path, b.path); c != 0 {
			return c
		}
		if a.dir == b.dir {
			return 0
		}
		if a.dir {
			return -1
		}
		return 1
	})
	kept := make([]ignoreEntry, 0, len(all))
	keptPaths := make(map[string]bool, len(all))
	for _, entry := range all {
		if keptPaths[entry.path] || hasKeptParent(entry.path, keptPaths) {
			continue
		}
		kept = append(kept, entry)
		keptPaths[entry.path] = true
	}
	return kept
}

// hasKeptParent reports whether an entry above rel is in kept.
func hasKeptParent(rel string, kept map[string]bool) bool {
	for parent := path.Dir(rel); parent != "." && parent != "/"; parent = path.Dir(parent) {
		if kept[parent] {
			return true
		}
	}
	return false
}

// excludedPaths returns the excluded paths plus .agents/work, cleaned and sorted.
func excludedPaths(excluded []string) []string {
	ex := make([]string, 0, len(excluded)+1)
	for _, item := range excluded {
		clean := path.Clean(filepath.ToSlash(item))
		if clean != "." && clean != "" {
			ex = append(ex, clean)
		}
	}
	ex = append(ex, ".agents/work")
	slices.Sort(ex)
	return slices.Compact(ex)
}

// copyPlan is what pear copies from the checkout to the worktree.
type copyPlan struct {
	items  []string
	pyvenv []string
}

// planCopy returns the paths to copy and the Python environments left out. It
// is a pure function of the ignored entries, the source and destination trees
// and the excluded paths. It stops when ctx ends.
func planCopy(ctx context.Context, entries []ignoreEntry, source, dest *treeNode, excluded []string) (copyPlan, error) {
	ex := excludedPaths(excluded)
	var result copyPlan
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return copyPlan{}, err
		}
		node, ok := source.lookup(entry.path)
		if !ok {
			continue
		}
		if err := result.walkPlan(ctx, entry.path, node, dest, source, ex); err != nil {
			return copyPlan{}, err
		}
	}
	return result, nil
}

// walkPlan adds one path and its children to the plan.
func (p *copyPlan) walkPlan(ctx context.Context, rel string, node, dest, source *treeNode, excluded []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if isExcludedPath(rel, excluded) {
		return nil
	}
	if env, ok := pythonEnvAncestor(rel, source); ok {
		p.addPyvenv(env)
		return nil
	}
	if node.kind == kindDir && node.children["pyvenv.cfg"] != nil {
		p.addPyvenv(rel)
		return nil
	}
	destNode, destExists := dest.lookup(rel)
	if node.kind != kindDir {
		if !destExists {
			p.items = append(p.items, rel)
		}
		return nil
	}
	if destExists && destNode.kind != kindDir {
		return nil
	}
	leftOut, err := containsLeftOut(ctx, rel, node, excluded)
	if err != nil {
		return err
	}
	if destExists || leftOut {
		return p.walkChildren(ctx, rel, node, dest, source, excluded)
	}
	p.items = append(p.items, rel)
	return nil
}

// walkChildren adds the children of one folder to the plan.
func (p *copyPlan) walkChildren(ctx context.Context, rel string, node, dest, source *treeNode, excluded []string) error {
	names := make([]string, 0, len(node.children))
	for name := range node.children {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := p.walkPlan(ctx, rel+"/"+name, node.children[name], dest, source, excluded); err != nil {
			return err
		}
	}
	return nil
}

// addPyvenv records a Python environment once.
func (p *copyPlan) addPyvenv(rel string) {
	if !slices.Contains(p.pyvenv, rel) {
		p.pyvenv = append(p.pyvenv, rel)
	}
}

// pythonEnvAncestor returns the nearest folder above rel that has a
// pyvenv.cfg child.
func pythonEnvAncestor(rel string, source *treeNode) (string, bool) {
	parts := strings.Split(rel, "/")
	for i := 1; i < len(parts); i++ {
		prefix := strings.Join(parts[:i], "/")
		node, ok := source.lookup(prefix)
		if ok && node.kind == kindDir && node.children["pyvenv.cfg"] != nil {
			return prefix, true
		}
	}
	return "", false
}

// isExcludedPath reports whether rel is an excluded path or below one.
func isExcludedPath(rel string, excluded []string) bool {
	for _, item := range excluded {
		if rel == item || strings.HasPrefix(rel, item+"/") {
			return true
		}
	}
	return false
}

// containsLeftOut reports whether a path at or below node is left out.
func containsLeftOut(ctx context.Context, rel string, node *treeNode, excluded []string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if isExcludedPath(rel, excluded) {
		return true, nil
	}
	if node.kind != kindDir {
		return false, nil
	}
	if node.children["pyvenv.cfg"] != nil {
		return true, nil
	}
	for name, child := range node.children {
		found, err := containsLeftOut(ctx, rel+"/"+name, child, excluded)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

// buildSourceTree builds the tree of the ignored entries in root. It never
// opens an excluded path.
func buildSourceTree(root string, entries []ignoreEntry, excluded []string) (*treeNode, error) {
	tree := newTree()
	ex := excludedPaths(excluded)
	for _, entry := range entries {
		if isExcludedPath(entry.path, ex) {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(entry.path))
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read ignored path %s: %w", full, err)
		}
		if info.IsDir() {
			node := tree.add(entry.path, kindDir)
			if err := walkSourceDir(root, entry.path, node, ex); err != nil {
				return nil, err
			}
			continue
		}
		kind := kindFile
		if info.Mode()&os.ModeSymlink != 0 {
			kind = kindSymlink
		}
		tree.add(entry.path, kind)
	}
	markPythonEnvs(root, "", tree)
	return tree, nil
}

// markPythonEnvs marks every folder below the tree root that has pyvenv.cfg
// on disk, also when pyvenv.cfg itself is not ignored.
func markPythonEnvs(root, rel string, node *treeNode) {
	names := make([]string, 0, len(node.children))
	for name := range node.children {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		child := node.children[name]
		if child.kind != kindDir {
			continue
		}
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		cfg := filepath.Join(root, filepath.FromSlash(childRel), "pyvenv.cfg")
		if info, err := os.Lstat(cfg); err == nil && !info.IsDir() {
			child.children["pyvenv.cfg"] = &treeNode{kind: kindFile}
		}
		markPythonEnvs(root, childRel, child)
	}
}

// walkSourceDir adds the contents of a folder of root to node without
// following links or opening excluded paths.
func walkSourceDir(root, rel string, node *treeNode, excluded []string) error {
	full := filepath.Join(root, filepath.FromSlash(rel))
	entries, err := os.ReadDir(full)
	if err != nil {
		return fmt.Errorf("read ignored folder %s: %w", full, err)
	}
	for _, entry := range entries {
		childRel := rel + "/" + entry.Name()
		if isExcludedPath(childRel, excluded) {
			continue
		}
		childFull := filepath.Join(root, filepath.FromSlash(childRel))
		info, err := os.Lstat(childFull)
		if err != nil {
			return fmt.Errorf("read ignored path %s: %w", childFull, err)
		}
		if info.IsDir() {
			child := node.add(entry.Name(), kindDir)
			if err := walkSourceDir(root, childRel, child, excluded); err != nil {
				return err
			}
			continue
		}
		kind := kindFile
		if info.Mode()&os.ModeSymlink != 0 {
			kind = kindSymlink
		}
		node.add(entry.Name(), kind)
	}
	return nil
}

// readTree builds the tree of every path in root. It never follows links.
func readTree(root string) (*treeNode, error) {
	tree := newTree()
	if err := walkTree(root, "", tree); err != nil {
		return nil, err
	}
	return tree, nil
}

// walkTree adds the contents of the folder full under node.
func walkTree(full, rel string, node *treeNode) error {
	entries, err := os.ReadDir(full)
	if err != nil {
		return fmt.Errorf("read folder %s: %w", full, err)
	}
	for _, entry := range entries {
		childRel := entry.Name()
		if rel != "" {
			childRel = rel + "/" + entry.Name()
		}
		childFull := filepath.Join(full, entry.Name())
		info, err := os.Lstat(childFull)
		if err != nil {
			return fmt.Errorf("read %s: %w", childFull, err)
		}
		if info.IsDir() {
			child := node.add(entry.Name(), kindDir)
			if err := walkTree(childFull, childRel, child); err != nil {
				return err
			}
			continue
		}
		kind := kindFile
		if info.Mode()&os.ModeSymlink != 0 {
			kind = kindSymlink
		}
		node.add(entry.Name(), kind)
	}
	return nil
}

// CopyIgnored copies the ignored files of the checkout into the worktree,
// leaving out excluded paths and Python environments.
func CopyIgnored(ctx context.Context, opts Options, target string) error {
	raw, err := git.IgnoredFiles(ctx, opts.Root)
	if err != nil {
		return err
	}
	entries := normaliseEntries(raw)
	source, err := buildSourceTree(opts.Root, entries, opts.Worktree.Exclude)
	if err != nil {
		return err
	}
	dest, err := readTree(target)
	if err != nil {
		return err
	}
	plan, err := planCopy(ctx, entries, source, dest, opts.Worktree.Exclude)
	if err != nil {
		return err
	}
	if len(opts.Worktree.Setup) == 0 && len(plan.pyvenv) > 0 {
		slices.Sort(plan.pyvenv)
		if len(plan.pyvenv) == 1 {
			opts.notice(fmt.Sprintf("pear did not copy the Python environment %s. Add worktree.setup to pear.yaml to make one.", plan.pyvenv[0]))
		} else {
			opts.notice(fmt.Sprintf("pear did not copy the Python environments %s. Add worktree.setup to pear.yaml to make them.", strings.Join(plan.pyvenv, ", ")))
		}
	}
	if len(plan.items) == 0 {
		return nil
	}
	return copyItems(ctx, opts.Root, target, plan.items)
}

// dirMeta is the rights and time of a folder that pear must keep.
type dirMeta struct {
	mode    fs.FileMode
	modTime time.Time
	created bool
}

// copyItems copies each item into the worktree with cp, one call for each
// parent folder and at most maxCopyNames names in one call.
func copyItems(ctx context.Context, source, target string, items []string) error {
	groups := map[string][]string{}
	for _, item := range items {
		parent := path.Dir(item)
		groups[parent] = append(groups[parent], item)
	}
	parents := make([]string, 0, len(groups))
	for parent := range groups {
		parents = append(parents, parent)
	}
	slices.Sort(parents)
	desired := map[string]dirMeta{}
	for _, parent := range parents {
		if err := ensureParent(source, target, parent, desired); err != nil {
			return err
		}
		relItems := groups[parent]
		slices.Sort(relItems)
		destParent := filepath.Join(target, filepath.FromSlash(parent)) + string(filepath.Separator)
		for start := 0; start < len(relItems); start += maxCopyNames {
			end := min(start+maxCopyNames, len(relItems))
			args := make([]string, 0, end-start)
			for _, item := range relItems[start:end] {
				args = append(args, filepath.Join(source, filepath.FromSlash(item)))
			}
			if err := runCopy(ctx, args, destParent); err != nil {
				return err
			}
		}
	}
	return restoreDirs(desired)
}

// ensureParent creates any missing folder from the source tree and records
// the rights and time of each parent folder to restore after the copy.
func ensureParent(source, target, parent string, desired map[string]dirMeta) error {
	prefixes := []string{"."}
	if parent != "." {
		parts := strings.Split(parent, "/")
		for i := range parts {
			prefixes = append(prefixes, strings.Join(parts[:i+1], "/"))
		}
	}
	for _, rel := range prefixes {
		if err := ensureParentDir(source, target, rel, desired); err != nil {
			return err
		}
	}
	return nil
}

// ensureParentDir creates one parent folder when missing and records its
// metadata.
func ensureParentDir(source, target, rel string, desired map[string]dirMeta) error {
	dest := filepath.Join(target, filepath.FromSlash(rel))
	info, err := os.Lstat(dest)
	if errors.Is(err, fs.ErrNotExist) {
		return createParentDir(source, dest, rel, desired)
	}
	if err != nil {
		return fmt.Errorf("read parent %s: %w", dest, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("parent %s is not a folder", dest)
	}
	if _, ok := desired[dest]; !ok {
		desired[dest] = dirMeta{mode: info.Mode().Perm(), modTime: info.ModTime()}
	}
	return nil
}

// createParentDir copies a missing parent folder and its metadata from the
// source tree.
func createParentDir(source, dest, rel string, desired map[string]dirMeta) error {
	src := filepath.Join(source, filepath.FromSlash(rel))
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("read parent %s: %w", src, err)
	}
	if !srcInfo.IsDir() {
		return fmt.Errorf("parent %s is not a folder", src)
	}
	mode := srcInfo.Mode().Perm()
	if err := os.Mkdir(dest, mode); err != nil {
		return fmt.Errorf("create parent %s: %w", dest, err)
	}
	desired[dest] = dirMeta{mode: mode, modTime: srcInfo.ModTime(), created: true}
	return nil
}

// restoreDirs restores the rights and times of parent folders from the
// deepest folder up.
func restoreDirs(desired map[string]dirMeta) error {
	paths := make([]string, 0, len(desired))
	for p := range desired {
		paths = append(paths, p)
	}
	slices.SortFunc(paths, func(a, b string) int {
		if d := len(b) - len(a); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	for _, p := range paths {
		meta := desired[p]
		if meta.created {
			if err := os.Chmod(p, meta.mode); err != nil {
				return fmt.Errorf("set rights of %s: %w", p, err)
			}
		}
		if err := os.Chtimes(p, meta.modTime, meta.modTime); err != nil {
			return fmt.Errorf("set time of %s: %w", p, err)
		}
	}
	return nil
}

// runCopy runs one cp call with the cancellation of pi.Run.
func runCopy(ctx context.Context, items []string, destParent string) error {
	args := []string{"-a", "--reflink=auto", "--"}
	if runtime.GOOS == "darwin" {
		args = []string{"-a", "-c", "--"}
	}
	args = append(args, items...)
	args = append(args, destParent)
	cmd := exec.CommandContext(ctx, "cp", args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	configureCancel(cmd)
	if err := cmd.Run(); err != nil {
		return proc.CommandError("cp", err, stderr.String())
	}
	return nil
}

// notice sends a notice when a receiver is set.
func (o Options) notice(lines ...string) {
	if o.Notice != nil {
		o.Notice(lines...)
	}
}
