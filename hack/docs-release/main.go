// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

// Command docs-release copies the Dev documentation to a new Fern release version.
//
// The command copies fern/pages/ to fern/versions/v<version>/pages/, rewrites
// relative references that leave the pages directory, creates
// fern/versions/v<version>.yml from fern/current.yml, and adds the release
// profile and version entry to fern/docs.yml. The dev profile moves to the
// new release.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

const versionVar = "NIM_OPERATOR_VERSION"

var (
	releasePattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	navPathPattern = regexp.MustCompile(`^(\s*(?:-\s+)?path:\s*["']?)(\S+)`)
	refPattern     = regexp.MustCompile(`((?:src|href)=["']|\]\(|from\s+["'])(\.\./[^"')\s]*)`)
)

func main() {
	version := flag.String("version", "", "release version to create, such as 3.2.0")
	fernDir := flag.String("fern-dir", "fern", "path to the Fern project directory")
	flag.Parse()

	if err := release(*fernDir, *version); err != nil {
		fmt.Fprintf(os.Stderr, "docs-release: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Created Fern version %s. Review the changes with git status and git diff.\n", *version)
}

func release(fernDir, version string) error {
	if !releasePattern.MatchString(version) {
		return fmt.Errorf("version %q must use the form MAJOR.MINOR.PATCH, such as 3.2.0", version)
	}
	name := "v" + version
	versionsDir := filepath.Join(fernDir, "versions")
	navFile := filepath.Join(versionsDir, name+".yml")
	versionDir := filepath.Join(versionsDir, name)
	for _, path := range []string{navFile, versionDir} {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%s already exists", path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	current, err := os.ReadFile(filepath.Join(fernDir, "current.yml"))
	if err != nil {
		return err
	}
	nav, err := versionNavigation(current, name)
	if err != nil {
		return fmt.Errorf("current.yml: %w", err)
	}

	docsFile := filepath.Join(fernDir, "docs.yml")
	docs, err := os.ReadFile(docsFile)
	if err != nil {
		return err
	}
	newDocs, err := addVersion(docs, version)
	if err != nil {
		return fmt.Errorf("docs.yml: %w", err)
	}

	if err := os.MkdirAll(versionsDir, 0o755); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(versionsDir, ".docs-release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	if err := copyPages(filepath.Join(fernDir, "pages"), filepath.Join(staging, "pages"), filepath.Join(versionDir, "pages")); err != nil {
		return err
	}
	if err := os.Rename(staging, versionDir); err != nil {
		return err
	}
	if err := os.WriteFile(navFile, nav, 0o644); err != nil {
		return err
	}
	return os.WriteFile(docsFile, newDocs, 0o644)
}

// versionNavigation points every page path in the Dev navigation at the release pages.
func versionNavigation(current []byte, name string) ([]byte, error) {
	lines := strings.SplitAfter(string(current), "\n")
	count := 0
	for i, line := range lines {
		m := navPathPattern.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		path := line[m[4]:m[5]]
		if !strings.HasPrefix(path, "./pages/") {
			return nil, fmt.Errorf("line %d: path %q is outside ./pages/", i+1, path)
		}
		lines[i] = line[:m[4]] + "./" + name + "/" + strings.TrimPrefix(path, "./") + line[m[5]:]
		count++
	}
	if count == 0 {
		return nil, errors.New("no page paths found")
	}
	return []byte(strings.Join(lines, "")), nil
}

// copyPages copies src to dst. Relative references in Markdown and MDX files
// that resolve outside src are rewritten for the final location, final.
func copyPages(src, dst, final string) error {
	src = filepath.Clean(src)
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if ext := filepath.Ext(path); ext == ".mdx" || ext == ".md" {
			data, err = rewriteRefs(data, src, path, filepath.Join(final, rel))
			if err != nil {
				return err
			}
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
}

func rewriteRefs(data []byte, root, srcFile, dstFile string) ([]byte, error) {
	var rewriteErr error
	out := refPattern.ReplaceAllFunc(data, func(match []byte) []byte {
		m := refPattern.FindSubmatch(match)
		ref := string(m[2])
		resolved := filepath.Join(filepath.Dir(srcFile), filepath.FromSlash(ref))
		if inside, err := filepath.Rel(root, resolved); err == nil && inside != ".." && !strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
			return match
		}
		absResolved, err := filepath.Abs(resolved)
		if err != nil {
			rewriteErr = err
			return match
		}
		absDst, err := filepath.Abs(filepath.Dir(dstFile))
		if err != nil {
			rewriteErr = err
			return match
		}
		newRef, err := filepath.Rel(absDst, absResolved)
		if err != nil {
			rewriteErr = fmt.Errorf("%s: %w", srcFile, err)
			return match
		}
		return append(append([]byte{}, m[1]...), filepath.ToSlash(newRef)...)
	})
	return out, rewriteErr
}

type lineEdit struct {
	line    int // zero-based index
	replace bool
	delete  bool
	before  bool
	text    []string
}

// addVersion adds a release profile and version entry to docs.yml and moves
// the dev profile to the release. The edits preserve the file's formatting.
func addVersion(docs []byte, version string) ([]byte, error) {
	name := "v" + version
	var doc yaml.Node
	if err := yaml.Unmarshal(docs, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("top level is not a mapping")
	}
	root := doc.Content[0]
	lines := strings.SplitAfter(string(docs), "\n")

	profiles, err := mappingValue(root, "profiles", yaml.MappingNode)
	if err != nil {
		return nil, err
	}
	if _, v := lookup(profiles, name); v != nil {
		return nil, fmt.Errorf("profile %s already exists", name)
	}
	devKey, dev := lookup(profiles, "dev")
	if dev == nil {
		return nil, errors.New("profiles has no dev profile")
	}
	varsKey, vars := lookup(dev, "vars")
	if vars == nil || vars.Kind != yaml.MappingNode {
		return nil, errors.New("profiles.dev has no vars mapping")
	}
	versionKey, devVersion := lookup(vars, versionVar)
	if devVersion == nil {
		return nil, fmt.Errorf("profiles.dev.vars has no %s", versionVar)
	}

	versions, err := mappingValue(root, "versions", yaml.SequenceNode)
	if err != nil {
		return nil, err
	}
	if len(versions.Content) == 0 {
		return nil, errors.New("versions is empty")
	}

	var edits []lineEdit

	// Release profile: a copy of the dev profile with the release version.
	indent := func(n *yaml.Node) string { return strings.Repeat(" ", n.Column-1) }
	profile := []string{
		indent(devKey) + name + ":\n",
		indent(varsKey) + "vars:\n",
	}
	for i := 0; i < len(vars.Content); i += 2 {
		k, v := vars.Content[i], vars.Content[i+1]
		if v.Kind != yaml.ScalarNode || k.Line != v.Line || strings.ContainsAny(v.Value, "\n") {
			return nil, fmt.Errorf("profiles.dev.vars.%s must be a single-line scalar", k.Value)
		}
		if k == versionKey {
			profile = append(profile, indent(k)+versionVar+": "+version+"\n")
			continue
		}
		profile = append(profile, lineWithNewline(lines[k.Line-1]))
	}
	edits = append(edits, lineEdit{line: maxLine(dev), text: profile})

	// Dev profile: move to the release.
	if devVersion.Line != versionKey.Line {
		return nil, fmt.Errorf("profiles.dev.vars.%s must be on one line", versionVar)
	}
	devLine := lines[devVersion.Line-1]
	edits = append(edits, lineEdit{
		line:    devVersion.Line - 1,
		replace: true,
		text:    []string{devLine[:devVersion.Column-1] + version + "\n"},
	})

	// Version entry: first in the list, and the default when the list has one.
	hadDefault := false
	for _, item := range versions.Content {
		if item.Kind != yaml.MappingNode {
			return nil, errors.New("versions entries must be mappings")
		}
		for _, key := range []string{"slug", "profile", "path"} {
			if _, v := lookup(item, key); v != nil && (v.Value == version || v.Value == name || v.Value == "./versions/"+name+".yml") {
				return nil, fmt.Errorf("versions already has an entry with %s %q", key, v.Value)
			}
		}
		if k, v := lookup(item, "default"); v != nil && v.Value == "true" {
			if k.Line != v.Line {
				return nil, errors.New("versions default must be on one line")
			}
			hadDefault = true
			edits = append(edits, lineEdit{line: k.Line - 1, delete: true})
		}
	}
	first := versions.Content[0]
	firstLine := lines[first.Line-1]
	dash := firstLine[:first.Column-1]
	cont := strings.Repeat(" ", len(dash))
	entry := []string{
		dash + "display-name: " + version + "\n",
		cont + "path: ./versions/" + name + ".yml\n",
		cont + "slug: " + version + "\n",
	}
	if hadDefault {
		entry = append(entry, cont+"default: true\n")
	}
	entry = append(entry, cont+"profile: "+name+"\n")
	edits = append(edits, lineEdit{line: first.Line - 1, before: true, text: entry})

	out := applyEdits(lines, edits)
	if err := verify(out, version); err != nil {
		return nil, fmt.Errorf("unexpected result: %w", err)
	}
	return out, nil
}

// applyEdits applies edits from the bottom up so that line indexes stay valid.
func applyEdits(lines []string, edits []lineEdit) []byte {
	slices.SortStableFunc(edits, func(a, b lineEdit) int { return b.line - a.line })
	for _, e := range edits {
		switch {
		case e.delete:
			lines = slices.Delete(lines, e.line, e.line+1)
		case e.replace:
			lines[e.line] = e.text[0]
		case e.before:
			lines = slices.Insert(lines, e.line, e.text...)
		default:
			lines = slices.Insert(lines, e.line+1, e.text...)
		}
	}
	return []byte(strings.Join(lines, ""))
}

func verify(docs []byte, version string) error {
	var parsed struct {
		Profiles map[string]struct {
			Vars map[string]string `yaml:"vars"`
		} `yaml:"profiles"`
		Versions []struct {
			Path    string `yaml:"path"`
			Slug    string `yaml:"slug"`
			Profile string `yaml:"profile"`
		} `yaml:"versions"`
	}
	if err := yaml.NewDecoder(bytes.NewReader(docs)).Decode(&parsed); err != nil {
		return err
	}
	name := "v" + version
	for _, p := range []string{"dev", name} {
		if got := parsed.Profiles[p].Vars[versionVar]; got != version {
			return fmt.Errorf("profiles.%s.vars.%s is %q", p, versionVar, got)
		}
	}
	v := parsed.Versions[0]
	if v.Path != "./versions/"+name+".yml" || v.Slug != version || v.Profile != name {
		return fmt.Errorf("first version entry is %+v", v)
	}
	return nil
}

func mappingValue(m *yaml.Node, key string, kind yaml.Kind) (*yaml.Node, error) {
	_, v := lookup(m, key)
	if v == nil || v.Kind != kind {
		return nil, fmt.Errorf("missing or malformed %s", key)
	}
	return v, nil
}

func lookup(m *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	if m.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i], m.Content[i+1]
		}
	}
	return nil, nil
}

// maxLine returns the zero-based index of the last line of n.
func maxLine(n *yaml.Node) int {
	last := n.Line - 1
	for _, c := range n.Content {
		last = max(last, maxLine(c))
	}
	return last
}

func lineWithNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}
