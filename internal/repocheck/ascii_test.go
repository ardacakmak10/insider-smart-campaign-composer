// Package repocheck depo genelindeki kurallari test olarak kontrol eder.
package repocheck

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const root = "../.."

// Kod dosyalari (CLAUDE.md "Kod dosyalarinda yalnizca ASCII"). Markdown ve
// Turkce veri dosyalari (.json, .txt) kuralin disindadir.
var (
	codeExts  = map[string]bool{".go": true, ".ts": true, ".vue": true, ".sql": true, ".yaml": true, ".yml": true, ".sh": true, ".conf": true}
	codeNames = map[string]bool{"Makefile": true, "Dockerfile": true, "web.Dockerfile": true, ".env.example": true, ".dockerignore": true, ".gitignore": true}
	skipDirs  = map[string]bool{".git": true, "node_modules": true, "dist": true, ".superpowers": true, "ai-sessions": true, "docs": true}
)

func isCode(name string) bool { return codeNames[name] || codeExts[filepath.Ext(name)] }

func TestIsCode(t *testing.T) {
	for _, n := range []string{"parse.go", "client.ts", "App.vue", "0001_init.up.sql", "compose.yaml", "smoke.sh", "nginx.conf", "Makefile", ".env.example"} {
		assert.True(t, isCode(n), n)
	}
	for _, n := range []string{"README.md", "tr.json", "cities.txt", "describe_tr.json"} {
		assert.False(t, isCode(n), n)
	}
}

func TestCodeFilesAreASCII(t *testing.T) {
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !isCode(d.Name()) {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		checked++
		sc := bufio.NewScanner(bytes.NewReader(b))
		sc.Buffer(make([]byte, 0, 64*1024), len(b)+1)
		for line := 1; sc.Scan(); line++ {
			for _, r := range sc.Text() {
				if r > 0x7f {
					t.Errorf("%s:%d: ASCII olmayan karakter %q; kod dosyalarinda ASCII Turkce yazin (CLAUDE.md)",
						strings.TrimPrefix(path, root+"/"), line, r)
					break
				}
			}
		}
		return sc.Err()
	})
	require.NoError(t, err)
	assert.Greater(t, checked, 50, "tarama kod dosyalarini bulamadi")
}
