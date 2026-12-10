package repocheck

// CLAUDE.md'deki kurallarin testleri (D70). Her test, kuralin adini ve ne
// yapilmasi gerektigini hata mesajinda soyler; ajan bunu okuyup duzeltir.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// goFiles, depodaki test disi Go dosyalarini root'a gore yollariyla dondurur.
func goFiles(t *testing.T, includeTests bool) []string {
	t.Helper()
	var out []string
	for _, dir := range []string{"internal", "cmd", "migrations"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || filepath.Ext(path) != ".go" {
				return nil
			}
			if !includeTests && strings.HasSuffix(path, "_test.go") {
				return nil
			}
			out = append(out, filepath.ToSlash(strings.TrimPrefix(path, root+"/")))
			return nil
		})
		require.NoError(t, err)
	}
	require.NotEmpty(t, out)
	return out
}

// --- SQL yalnizca repository katmaninda (CLAUDE.md "SQL") ---

var sqlLiteral = regexp.MustCompile(`\b(SELECT|INSERT\s+INTO|UPDATE\s+[a-z_]+\s+SET|DELETE\s+FROM|CREATE\s+TABLE|ALTER\s+TABLE)\b`)

// SQL yazmasina izin verilen yerler ve nedeni.
var sqlAllowed = map[string]string{
	"internal/repository/":  "repository katmani",
	"internal/segment/":     "DSL derleyicisi: dogrulanmis DSL'den parametreli SQL uretir (D14)",
	"internal/platform/db/": "migration calistiricisi ve test veritabani",
	"migrations/":           "migration adimlari (GORM Migrator ile ifade edilemeyen kisit ve veri adimlari)",
}

func sqlAllowedPath(p string) bool {
	for prefix := range sqlAllowed {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

func TestSQLOnlyInRepositoryLayer(t *testing.T) {
	fset := token.NewFileSet()
	for _, p := range goFiles(t, false) {
		if sqlAllowedPath(p) {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(root, p), nil, parser.SkipObjectResolution)
		require.NoError(t, err, p)
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err == nil && sqlLiteral.MatchString(s) {
				t.Errorf("%s: SQL yalnizca internal/repository'de yazilir (CLAUDE.md SQL); sorguyu bir repository metoduna tasi: %.60q",
					fset.Position(lit.Pos()), s)
			}
			return true
		})
	}
}

func TestSQLLiteralPattern(t *testing.T) {
	for _, s := range []string{"SELECT id FROM users", "INSERT INTO deliveries (a) VALUES ($1)", "UPDATE campaigns SET status = $1", "DELETE FROM sessions"} {
		assert.True(t, sqlLiteral.MatchString(s), s)
	}
	for _, s := range []string{"DELETE /sent", "Select a channel", "update", "segment"} {
		assert.False(t, sqlLiteral.MatchString(s), s)
	}
}

// --- Her Go paketinin testi var (CLAUDE.md "Testler": TDD) ---

// Testsiz kalabilecek paketler ve nedeni. Yeni bir istisna eklemek bilincli bir karardir.
var untestedOK = map[string]string{
	"cmd/mockprovider":            "yalnizca main; mantik internal/mockprovider'da test edilir",
	"internal/platform/db/dbtest": "test yardimcisi; onu kullanan tum DB testleri calistirir",
	"internal/platform/metrics":   "yalnizca Prometheus metrik tanimlari",
	"migrations":                  "adimlar internal/platform/db/migrate_test.go ve schema_test.go'da (golden sema) test edilir",
}

func TestEveryPackageHasTests(t *testing.T) {
	src := map[string]bool{}
	tests := map[string]bool{}
	for _, p := range goFiles(t, true) {
		dir := filepath.ToSlash(filepath.Dir(p))
		if strings.HasSuffix(p, "_test.go") {
			tests[dir] = true
		} else {
			src[dir] = true
		}
	}
	for dir := range src {
		if tests[dir] || untestedOK[dir] != "" {
			continue
		}
		t.Errorf("%s paketinin testi yok; once testi yaz (TDD, CLAUDE.md Testler)", dir)
	}
	for dir := range untestedOK {
		if tests[dir] {
			t.Errorf("%s artik test iceriyor; untestedOK listesinden cikar", dir)
		}
	}
}

// --- Migration adimlari ardisik ve geri alinabilir (CLAUDE.md "SQL") ---

var migrationName = regexp.MustCompile(`^(\d{4})_[a-z0-9_]+\.go$`)

// Her adim migrations/000N_ad.go dosyasidir; numaralar 1'den ardisiktir ve
// dosya hem upN hem downN fonksiyonunu tanimlar (migrations.All bunlari siralar).
func TestMigrationsArePairedAndSequential(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(root, "migrations"))
	require.NoError(t, err)
	seen := map[int]string{}
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		b, err := os.ReadFile(filepath.Join(root, "migrations", e.Name()))
		require.NoError(t, err)
		seen[n] = string(b)
	}
	require.NotEmpty(t, seen)
	for n := 1; n <= len(seen); n++ {
		src, ok := seen[n]
		if !assert.True(t, ok, "migration %04d yok; numaralar ardisik olmali", n) {
			continue
		}
		assert.Contains(t, src, fmt.Sprintf("func up%04d(", n), "migration %04d: Up adimi yok", n)
		assert.Contains(t, src, fmt.Sprintf("func down%04d(", n), "migration %04d: Down adimi yok", n)
	}
}

// migrations.sha256 commit'lenmis migration adimlarinin (migrations/000N_ad.go)
// ozetini sabitler. Yeni bir adim eklenince satiri eklenir; var olan bir satirin
// degismesi, uygulanmis bir migration'in duzenlendigi anlamina gelir: kurulu
// veritabanlari degisikligi hic gormez, yalniz yeni kurulumlar gorur.
func TestAppliedMigrationsAreNotEdited(t *testing.T) {
	pinned := readLines(t, "testdata/migrations.sha256")
	got := map[string]string{}
	entries, err := os.ReadDir(filepath.Join(root, "migrations"))
	require.NoError(t, err)
	for _, e := range entries {
		if !migrationStep.MatchString(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, "migrations", e.Name()))
		require.NoError(t, err)
		sum := sha256.Sum256(b)
		got[e.Name()] = hex.EncodeToString(sum[:])
	}
	require.NotEmpty(t, got)
	for _, line := range pinned {
		sum, name, ok := strings.Cut(line, "  ")
		require.True(t, ok, "gecersiz satir: %q", line)
		if g, ok := got[name]; !ok {
			t.Errorf("%s silinmis; uygulanmis migration silinmez", name)
		} else if g != sum {
			t.Errorf("%s degismis; uygulanmis migration duzenlenmez, yeni bir 000N adimi ekle (skill: add-migration)", name)
		}
		delete(got, name)
	}
	for name, sum := range got {
		t.Errorf("yeni migration %s: internal/repocheck/testdata/migrations.sha256'ya ekle:\n%s  %s", name, sum, name)
	}
}

// migrationStep bir migration adiminin dosya adidir (testler haric).
var migrationStep = regexp.MustCompile(`^\d{4}_[a-z0-9_]+\.go$`)

// --- Yeni bagimlilik onaysiz eklenmez (CLAUDE.md "Kararlar ve bagimliliklar") ---

// dependencies.txt onaylanmis dogrudan bagimliliklarin listesidir. Listede
// olmayan bir bagimlilik testi dusurur: once kullaniciya alternatifi soylenir,
// onay alinir, sonra satir eklenir. .claude/settings.json go.mod ve
// web/package.json duzenlemelerini de kullanici onayina baglar.
func TestDependenciesAreApproved(t *testing.T) {
	approved := map[string]bool{}
	for _, l := range readLines(t, "testdata/dependencies.txt") {
		approved[l] = true
	}
	var deps []string
	deps = append(deps, goDirectDeps(t)...)
	deps = append(deps, npmDeps(t)...)
	for _, d := range deps {
		if !approved[d] {
			t.Errorf("onaylanmamis bagimlilik %q: once kullaniciya alternatifini (or. standart kutuphane) soyle ve onay al; onaydan sonra internal/repocheck/testdata/dependencies.txt'e ekle", d)
		}
		delete(approved, d)
	}
	for d := range approved {
		t.Errorf("%q artik kullanilmiyor; dependencies.txt'ten cikar", d)
	}
}

func goDirectDeps(t *testing.T) []string {
	f, err := os.Open(filepath.Join(root, "go.mod"))
	require.NoError(t, err)
	defer f.Close()
	var out []string
	inBlock := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case l == "require (":
			inBlock = true
		case inBlock && l == ")":
			inBlock = false
		case strings.HasPrefix(l, "require ") && !strings.HasSuffix(l, "("):
			l = strings.TrimPrefix(l, "require ")
			fallthrough
		case inBlock && l != "":
			if strings.Contains(l, "// indirect") {
				continue
			}
			out = append(out, "go "+strings.Fields(l)[0])
		}
	}
	require.NoError(t, sc.Err())
	return out
}

func npmDeps(t *testing.T) []string {
	b, err := os.ReadFile(filepath.Join(root, "web", "package.json"))
	require.NoError(t, err)
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	require.NoError(t, json.Unmarshal(b, &pkg))
	var out []string
	for name := range pkg.Dependencies {
		out = append(out, "npm "+name)
	}
	for name := range pkg.DevDependencies {
		out = append(out, "npm "+name)
	}
	sort.Strings(out)
	return out
}

// readLines bos olmayan ve # ile baslamayan satirlari dondurur.
func readLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && !strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}
