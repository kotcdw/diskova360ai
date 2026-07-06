package marketplace

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPlugin(name string) PluginManifest {
	return PluginManifest{
		Name:        name,
		Description: "Test plugin " + name,
		Version:     "1.0.0",
		Author:      "test",
		DownloadURL: "",
		Tags:        []string{"test"},
	}
}

func TestFetchIndex(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := RegistryIndex{
			Name: "test-registry",
			Plugins: []PluginManifest{
				testPlugin("plugin-a"),
				testPlugin("plugin-b"),
			},
		}
		json.NewEncoder(w).Encode(index)
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "")
	index, err := mgr.FetchIndex(srv.URL)
	if err != nil {
		t.Fatalf("FetchIndex failed: %v", err)
	}
	if len(index.Plugins) != 2 {
		t.Errorf("expected 2 plugins, got %d", len(index.Plugins))
	}
	if index.Plugins[0].Name != "plugin-a" {
		t.Errorf("expected plugin-a, got %s", index.Plugins[0].Name)
	}
}

func TestFetchIndexError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "")
	_, err := mgr.FetchIndex(srv.URL)
	if err == nil {
		t.Fatal("expected error for bad status")
	}
}

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(RegistryIndex{
			Name: "test",
			Plugins: []PluginManifest{
				{Name: "code-formatter", Description: "Formats your code"},
				{Name: "linter", Description: "Lints your code"},
				{Name: "deploy", Description: "Deploys to production"},
			},
		})
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), srv.URL)

	results, err := mgr.Search("lint")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result for 'lint', got %d", len(results))
	}
	if results[0].Name != "linter" {
		t.Errorf("expected linter, got %s", results[0].Name)
	}

	all, _ := mgr.Search("")
	if len(all) != 3 {
		t.Errorf("expected 3 results for empty search, got %d", len(all))
	}
}

func TestInstallAndUninstall(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir, "")

	manifest := testPlugin("test-plugin")
	manifest.DownloadURL = "http://example.com/plugin.zip"

	// Override install to write a mock manifest since we can't download
	mgr.registryURL = ""
	manifestFile := filepath.Join(dir, "test-plugin", "manifest.json")
	os.MkdirAll(filepath.Dir(manifestFile), 0755)
	data, _ := json.MarshalIndent(manifest, "", "  ")
	os.WriteFile(manifestFile, data, 0644)

	mgr.LoadInstalled()

	installed := mgr.ListInstalled()
	if len(installed) != 1 {
		t.Errorf("expected 1 installed plugin, got %d", len(installed))
	}

	info, ok := mgr.GetInfo("test-plugin")
	if !ok {
		t.Fatal("expected to find test-plugin")
	}
	if info.Version != "1.0.0" {
		t.Errorf("expected version 1.0.0, got %s", info.Version)
	}

	err := mgr.Uninstall("test-plugin")
	if err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}

	_, ok = mgr.GetInfo("test-plugin")
	if ok {
		t.Error("expected plugin to be removed after uninstall")
	}
	if _, err := os.Stat(filepath.Join(dir, "test-plugin")); !os.IsNotExist(err) {
		t.Error("expected plugin directory to be removed")
	}
}

func TestInstallByNameNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(RegistryIndex{
			Name:    "test",
			Plugins: []PluginManifest{{Name: "existing", Description: "exists"}},
		})
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), srv.URL)
	_, err := mgr.InstallByName("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent plugin")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("expected 'not found' error, got %s", err.Error())
	}
}

func TestLoadInstalledEmptyDir(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir, "")
	// No plugins installed
	installed := mgr.ListInstalled()
	if len(installed) != 0 {
		t.Errorf("expected 0 plugins, got %d", len(installed))
	}
}

func TestMultipleInstalled(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir, "")

	for _, name := range []string{"alpha", "beta", "gamma"} {
		manifest := testPlugin(name)
		manifestFile := filepath.Join(dir, name, "manifest.json")
		os.MkdirAll(filepath.Dir(manifestFile), 0755)
		data, _ := json.MarshalIndent(manifest, "", "  ")
		os.WriteFile(manifestFile, data, 0644)
	}

	mgr.LoadInstalled()
	installed := mgr.ListInstalled()
	if len(installed) != 3 {
		t.Errorf("expected 3 installed plugins, got %d", len(installed))
	}
}
