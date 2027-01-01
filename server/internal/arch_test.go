package internal_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const modulePrefix = "github.com/etkan/server/"

// TestDDDArchitectureBoundaries mechanically enforces ADR-0008 across all non-test Go files:
//  1. Bounded Context domain/ packages never import infrastructure, HTTP, DB, or other modules.
//  2. No Bounded Context imports another Bounded Context outside its contracts/ package.
//  3. internal/shared/ never imports internal/modules/, internal/platform/, or internal/app/.
//  4. internal/platform/ never imports internal/modules/.
func TestDDDArchitectureBoundaries(t *testing.T) {
	fset := token.NewFileSet()

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		file, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Errorf("parse %s: %v", path, parseErr)
			return nil
		}

		relDir := filepath.ToSlash(filepath.Dir(path))
		for _, imp := range file.Imports {
			impPath := strings.Trim(imp.Path.Value, `"`)
			checkImportRules(t, path, relDir, impPath)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal tree: %v", err)
	}
}

func checkImportRules(t *testing.T, filePath, relDir, impPath string) {
	t.Helper()

	// Rule 3: shared/ is a pure Shared Kernel — zero reverse leakage.
	if strings.HasPrefix(relDir, "shared") {
		for _, forbidden := range []string{
			modulePrefix + "internal/modules/",
			modulePrefix + "internal/platform/",
			modulePrefix + "internal/app",
		} {
			if strings.HasPrefix(impPath, forbidden) {
				t.Errorf("DDD violation [shared kernel]: %s must not import %s", filePath, impPath)
			}
		}
	}

	// Rule 4: platform/ stays domain-agnostic — never imports modules/.
	if strings.HasPrefix(relDir, "platform") {
		if strings.HasPrefix(impPath, modulePrefix+"internal/modules/") {
			t.Errorf("DDD violation [platform purity]: %s must not import module %s", filePath, impPath)
		}
	}

	// Rules 1 & 2: Bounded Context isolation under modules/<ctx>/...
	if !strings.HasPrefix(relDir, "modules/") {
		return
	}
	parts := strings.Split(relDir, "/")
	if len(parts) < 2 {
		return
	}
	ownCtx := parts[1]

	// Rule 1: domain/ must have zero infrastructure or cross-module dependencies.
	if len(parts) >= 3 && parts[2] == "domain" {
		forbiddenDomainImports := []string{
			"github.com/gin-gonic/gin",
			"github.com/jackc/pgx",
			"github.com/redis/go-redis",
			"net/http",
			"database/sql",
			modulePrefix + "internal/modules/",
			modulePrefix + "internal/platform/",
			modulePrefix + "internal/infrastructure/",
			modulePrefix + "internal/app",
		}
		for _, forbidden := range forbiddenDomainImports {
			if impPath == forbidden || strings.HasPrefix(impPath, forbidden) {
				t.Errorf("DDD violation [domain purity]: %s must not import %s", filePath, impPath)
			}
		}
	}

	// Rule 2: Cross-context imports are only allowed via <other>/contracts.
	const modulesImportPrefix = modulePrefix + "internal/modules/"
	if strings.HasPrefix(impPath, modulesImportPrefix) {
		target := strings.TrimPrefix(impPath, modulesImportPrefix)
		targetParts := strings.Split(target, "/")
		targetCtx := targetParts[0]
		if targetCtx != ownCtx {
			allowed := len(targetParts) >= 2 && targetParts[1] == "contracts"
			if !allowed {
				t.Errorf("DDD violation [bounded context wall]: %s (%s) must only import %s via contracts/, got %s",
					filePath, ownCtx, targetCtx, impPath)
			}
		}
	}
}

// TestSQLCPerModuleIsolation ensures every sqlc entry in server/sqlc.yaml emits into a
// module-private adapters/postgres/sqlcgen package with omit_unused_structs enabled (ADR-0008, ADR-0009).
func TestSQLCPerModuleIsolation(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "sqlc.yaml"))
	if err != nil {
		t.Fatalf("read sqlc.yaml: %v", err)
	}

	var cfg struct {
		SQL []struct {
			Queries string `yaml:"queries"`
			Gen     struct {
				Go struct {
					Out               string `yaml:"out"`
					OmitUnusedStructs bool   `yaml:"omit_unused_structs"`
				} `yaml:"go"`
			} `yaml:"gen"`
		} `yaml:"sql"`
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse sqlc.yaml: %v", err)
	}
	if len(cfg.SQL) == 0 {
		t.Fatalf("sqlc.yaml must define at least one sql entry")
	}

	for i, entry := range cfg.SQL {
		if !entry.Gen.Go.OmitUnusedStructs {
			t.Errorf("sqlc.yaml sql[%d] (%s): omit_unused_structs must be true so foreign tables are not generated", i, entry.Queries)
		}
		if !strings.HasPrefix(entry.Gen.Go.Out, "internal/modules/") || !strings.HasSuffix(entry.Gen.Go.Out, "/adapters/postgres/sqlcgen") {
			t.Errorf("sqlc.yaml sql[%d]: out=%q must target internal/modules/<ctx>/adapters/postgres/sqlcgen", i, entry.Gen.Go.Out)
		}
	}
}
