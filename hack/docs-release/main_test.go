// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testDocs = `title: Test
profiles:
  dev:
    vars:
      OTHER: "kept"
      NIM_OPERATOR_VERSION: 3.1.4
  v3.1.4:
    vars:
      NIM_OPERATOR_VERSION: 3.1.4
versions:
- display-name: 3.1.4
  path: ./versions/v3.1.4.yml
  slug: 3.1.4
  default: true
  profile: v3.1.4
- display-name: Dev
  path: ./current.yml
  slug: dev
  profile: dev
`

const testCurrent = `landing-page:
  page: Home
  path: ./pages/index.mdx
navigation:
  - section: Docs
    contents:
      - page: Home
        path: ./pages/index.mdx
      - page: Guide
        path: ./pages/sub/guide.mdx
`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func setup(t *testing.T) string {
	t.Helper()
	fern := filepath.Join(t.TempDir(), "fern")
	writeFile(t, filepath.Join(fern, "docs.yml"), testDocs)
	writeFile(t, filepath.Join(fern, "current.yml"), testCurrent)
	writeFile(t, filepath.Join(fern, "pages", "index.mdx"),
		`<Code src="../../manifests/a.yaml" />`+"\n"+
			`[Download](_includes/file.yaml) and [Guide](/guide) and [Up](../../README.md)`+"\n")
	writeFile(t, filepath.Join(fern, "pages", "sub", "guide.mdx"),
		`<Code src="../../../manifests/b.yaml" />`+"\n"+`<img src="../_images/x.png" />`+"\n")
	writeFile(t, filepath.Join(fern, "pages", "_images", "x.png"), "png")
	return fern
}

func TestRelease(t *testing.T) {
	fern := setup(t)
	if err := release(fern, "3.2.0"); err != nil {
		t.Fatal(err)
	}

	wantDocs := `title: Test
profiles:
  dev:
    vars:
      OTHER: "kept"
      NIM_OPERATOR_VERSION: 3.2.0
  v3.2.0:
    vars:
      OTHER: "kept"
      NIM_OPERATOR_VERSION: 3.2.0
  v3.1.4:
    vars:
      NIM_OPERATOR_VERSION: 3.1.4
versions:
- display-name: 3.2.0
  path: ./versions/v3.2.0.yml
  slug: 3.2.0
  default: true
  profile: v3.2.0
- display-name: 3.1.4
  path: ./versions/v3.1.4.yml
  slug: 3.1.4
  profile: v3.1.4
- display-name: Dev
  path: ./current.yml
  slug: dev
  profile: dev
`
	if got := readFile(t, filepath.Join(fern, "docs.yml")); got != wantDocs {
		t.Errorf("docs.yml:\n%s\nwant:\n%s", got, wantDocs)
	}

	wantNav := strings.ReplaceAll(testCurrent, "./pages/", "./v3.2.0/pages/")
	if got := readFile(t, filepath.Join(fern, "versions", "v3.2.0.yml")); got != wantNav {
		t.Errorf("v3.2.0.yml:\n%s\nwant:\n%s", got, wantNav)
	}

	pages := filepath.Join(fern, "versions", "v3.2.0", "pages")
	wantIndex := `<Code src="../../../../manifests/a.yaml" />` + "\n" +
		`[Download](_includes/file.yaml) and [Guide](/guide) and [Up](../../../../README.md)` + "\n"
	if got := readFile(t, filepath.Join(pages, "index.mdx")); got != wantIndex {
		t.Errorf("index.mdx:\n%s\nwant:\n%s", got, wantIndex)
	}
	wantGuide := `<Code src="../../../../../manifests/b.yaml" />` + "\n" + `<img src="../_images/x.png" />` + "\n"
	if got := readFile(t, filepath.Join(pages, "sub", "guide.mdx")); got != wantGuide {
		t.Errorf("guide.mdx:\n%s\nwant:\n%s", got, wantGuide)
	}
	if got := readFile(t, filepath.Join(pages, "_images", "x.png")); got != "png" {
		t.Errorf("x.png = %q", got)
	}

	entries, err := os.ReadDir(filepath.Join(fern, "versions"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("versions/ has %d entries, want v3.2.0 and v3.2.0.yml", len(entries))
	}
}

func TestReleaseErrors(t *testing.T) {
	tests := []struct {
		name    string
		version string
		prepare func(t *testing.T, fern string)
		want    string
	}{
		{name: "invalid version", version: "3.2", want: "MAJOR.MINOR.PATCH"},
		{name: "leading v", version: "v3.2.0", want: "MAJOR.MINOR.PATCH"},
		{name: "existing profile", version: "3.1.4", want: "profile v3.1.4 already exists"},
		{
			name:    "existing directory",
			version: "3.2.0",
			prepare: func(t *testing.T, fern string) {
				writeFile(t, filepath.Join(fern, "versions", "v3.2.0", "pages", "index.mdx"), "")
			},
			want: "already exists",
		},
		{
			name:    "path outside pages",
			version: "3.2.0",
			prepare: func(t *testing.T, fern string) {
				writeFile(t, filepath.Join(fern, "current.yml"), testCurrent+"      - page: Other\n        path: ./other/page.mdx\n")
			},
			want: "outside ./pages/",
		},
		{
			name:    "no dev profile",
			version: "3.2.0",
			prepare: func(t *testing.T, fern string) {
				writeFile(t, filepath.Join(fern, "docs.yml"), strings.Replace(testDocs, "  dev:", "  nightly:", 1))
			},
			want: "no dev profile",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fern := setup(t)
			if tt.prepare != nil {
				tt.prepare(t, fern)
			}
			before := readFile(t, filepath.Join(fern, "docs.yml"))
			err := release(fern, tt.version)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("release() error = %v, want %q", err, tt.want)
			}
			if after := readFile(t, filepath.Join(fern, "docs.yml")); after != before {
				t.Error("docs.yml changed after an error")
			}
		})
	}
}

// TestRepositoryLayout runs the release against the repository's docs.yml and current.yml.
func TestRepositoryLayout(t *testing.T) {
	fern := setup(t)
	for _, f := range []string{"docs.yml", "current.yml"} {
		writeFile(t, filepath.Join(fern, f), readFile(t, filepath.Join("..", "..", "fern", f)))
	}
	if err := os.RemoveAll(filepath.Join(fern, "pages")); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(fern, "pages"), os.DirFS(filepath.Join("..", "..", "fern", "pages"))); err != nil {
		t.Fatal(err)
	}
	if err := release(fern, "99.0.0"); err != nil {
		t.Fatal(err)
	}
}
