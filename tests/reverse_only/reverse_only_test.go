package reverseonly

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gemini-web-runtime/internal/app"
	"gemini-web-runtime/internal/config"
	"gemini-web-runtime/internal/domain"
)

func TestProductionSourcesContainNoForbiddenDependencies(t *testing.T) {
	forbidden := []string{
		"google.golang.org/genai",
		"github.com/google/generative-ai-go",
		"github.com/googleapis/go-genai",
		"cloud.google.com/go/vertexai",
		"cloud.google.com/go/aiplatform",
		"playwright",
		"selenium",
		"chromedp",
		"go-openai",
		"github.com/openai/",
		"github.com/anthropics/",
		"anthropic-sdk-go",
	}
	assertProductionSourcesDoNotContain(t, forbidden)
}

func TestProductionSourcesContainNoForbiddenHosts(t *testing.T) {
	forbidden := []string{
		"generativelanguage.googleapis.com",
		"aiplatform.googleapis.com",
		"openai.com",
		"api.anthropic.com",
	}
	assertProductionSourcesDoNotContain(t, forbidden)
}

func TestFixedEngineIsConsistentAcrossLayers(t *testing.T) {
	if got, want := app.Engine(), config.EngineGeminiWebReverse; got != want {
		t.Fatalf("app engine = %q, config engine = %q", got, want)
	}
	if got, want := string(domain.EngineGeminiWebReverse), config.EngineGeminiWebReverse; got != want {
		t.Fatalf("domain engine = %q, config engine = %q", got, want)
	}
}

func TestCIRunsBothReverseOnlyScans(t *testing.T) {
	root := projectRoot(t)
	workflow, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("ReadFile(ci.yml) error = %v", err)
	}
	for _, script := range []string{
		"bash scripts/check-forbidden-deps.sh",
		"bash scripts/check-forbidden-hosts.sh",
	} {
		if !strings.Contains(string(workflow), script) {
			t.Fatalf("CI does not run %q", script)
		}
	}
}

func assertProductionSourcesDoNotContain(t *testing.T, forbidden []string) {
	t.Helper()
	for _, file := range productionFiles(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", file, err)
		}
		lower := strings.ToLower(string(data))
		for _, term := range forbidden {
			if strings.Contains(lower, strings.ToLower(term)) {
				t.Errorf("forbidden production reference %q in %s", term, relativeToRoot(t, file))
			}
		}
	}
}

func productionFiles(t *testing.T) []string {
	t.Helper()
	root := projectRoot(t)
	var files []string
	err := filepath.WalkDir(root, func(file string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch relative {
			case "docs", "references", "scripts", "tests", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".go", ".yaml", ".yml":
			files = append(files, file)
		default:
			if relative == "go.mod" || relative == "go.sum" {
				files = append(files, file)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir(%q) error = %v", root, err)
	}
	return files
}

func projectRoot(t *testing.T) string {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("could not find project root")
		}
		current = parent
	}
}

func relativeToRoot(t *testing.T, path string) string {
	t.Helper()
	relative, err := filepath.Rel(projectRoot(t), path)
	if err != nil {
		t.Fatalf("Rel(%q) error = %v", path, err)
	}
	return relative
}
