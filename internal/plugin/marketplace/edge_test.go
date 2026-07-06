package marketplace

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFetchIndexInvalidURL(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	_, err := mgr.FetchIndex("http://nonexistent-registry.example.com")
	if err == nil {
		t.Fatal("expected error for invalid URL")
	}
}

func TestFetchIndexMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{bad json`))
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "")
	_, err := mgr.FetchIndex(srv.URL)
	if err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}

func TestFetchIndexEmptyResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), "")
	index, err := mgr.FetchIndex(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(index.Plugins) != 0 {
		t.Errorf("expected 0 plugins, got %d", len(index.Plugins))
	}
}

func TestSearchNoMatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(RegistryIndex{
			Name: "test",
			Plugins: []PluginManifest{
				{Name: "alpha", Description: "first plugin"},
			},
		})
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir(), srv.URL)
	results, err := mgr.Search("zzzzz")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestSearchRegistryError(t *testing.T) {
	mgr := NewManager(t.TempDir(), "http://invalid.example.com")
	_, err := mgr.Search("test")
	if err == nil {
		t.Fatal("expected error for unreachable registry")
	}
}

func TestInstallByNameEmptyName(t *testing.T) {
	mgr := NewManager(t.TempDir(), "http://example.com")
	_, err := mgr.InstallByName("")
	if err == nil {
		t.Fatal("expected error for empty name")
	}
}

func TestUninstallNonexistent(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	// Uninstall on nonexistent plugin should not error (os.RemoveAll is idempotent)
	err := mgr.Uninstall("nonexistent-plugin")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	// Verify it's not in the installed map
	_, ok := mgr.GetInfo("nonexistent-plugin")
	if ok {
		t.Fatal("expected plugin to not be installed")
	}
}

func TestGetInfoNonexistent(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	_, ok := mgr.GetInfo("nonexistent")
	if ok {
		t.Fatal("expected false for nonexistent plugin")
	}
}

func TestLoadInstalledSkipsInvalidManifests(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir, "")

	// Valid plugin
	validDir := filepath.Join(dir, "valid-plugin")
	os.MkdirAll(validDir, 0755)
	data, _ := json.Marshal(testPlugin("valid-plugin"))
	os.WriteFile(filepath.Join(validDir, "manifest.json"), data, 0644)

	// Invalid manifest (not valid JSON)
	invalidDir := filepath.Join(dir, "invalid-plugin")
	os.MkdirAll(invalidDir, 0755)
	os.WriteFile(filepath.Join(invalidDir, "manifest.json"), []byte(`{bad json`), 0644)

	// Empty dir
	emptyDir := filepath.Join(dir, "empty-plugin")
	os.MkdirAll(emptyDir, 0755)

	mgr.LoadInstalled()
	installed := mgr.ListInstalled()
	if len(installed) != 1 {
		t.Errorf("expected 1 valid installed plugin, got %d", len(installed))
	}
}

func TestListInstalledEmpty(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	installed := mgr.ListInstalled()
	if len(installed) != 0 {
		t.Errorf("expected 0 plugins, got %d", len(installed))
	}
}

func TestManagerConcurrency(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	done := make(chan bool, 2)
	go func() {
		mgr.LoadInstalled()
		mgr.ListInstalled()
		done <- true
	}()
	go func() {
		mgr.ListInstalled()
		mgr.LoadInstalled()
		done <- true
	}()
	<-done
	<-done
}
