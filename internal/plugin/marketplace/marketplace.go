package marketplace

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type PluginManifest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	Author      string `json:"author"`
	License     string `json:"license"`
	Homepage    string `json:"homepage"`
	DownloadURL string `json:"download_url"`
	Checksum    string `json:"checksum"`
	MinVersion  string `json:"min_version,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

type RegistryIndex struct {
	URL       string           `json:"url"`
	Name      string           `json:"name"`
	UpdatedAt time.Time        `json:"updated_at"`
	Plugins   []PluginManifest `json:"plugins"`
}

type InstallResult struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Path    string `json:"path"`
	Error   string `json:"error,omitempty"`
}

type Manager struct {
	mu           sync.RWMutex
	installDir   string
	installed    map[string]PluginManifest
	registryURL  string
	httpClient   *http.Client
	defaultIndex string
}

func NewManager(installDir, registryURL string) *Manager {
	return &Manager{
		installDir:   installDir,
		registryURL:  registryURL,
		installed:    make(map[string]PluginManifest),
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		defaultIndex: "https://raw.githubusercontent.com/diskovaai/plugins/main/index.json",
	}
}

func (m *Manager) FetchIndex(url string) (*RegistryIndex, error) {
	if url == "" {
		url = m.registryURL
	}
	if url == "" {
		url = m.defaultIndex
	}

	resp, err := m.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("fetch index: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry returned status %d", resp.StatusCode)
	}

	var index RegistryIndex
	if err := json.NewDecoder(resp.Body).Decode(&index); err != nil {
		return nil, fmt.Errorf("decode index: %w", err)
	}
	index.URL = url
	return &index, nil
}

func (m *Manager) Search(query string) ([]PluginManifest, error) {
	index, err := m.FetchIndex("")
	if err != nil {
		return nil, err
	}

	if query == "" {
		return index.Plugins, nil
	}

	query = strings.ToLower(query)
	var results []PluginManifest
	for _, p := range index.Plugins {
		if strings.Contains(strings.ToLower(p.Name), query) ||
			strings.Contains(strings.ToLower(p.Description), query) {
			results = append(results, p)
		}
	}
	return results, nil
}

func (m *Manager) Install(manifest PluginManifest) (*InstallResult, error) {
	if manifest.DownloadURL == "" {
		return nil, fmt.Errorf("plugin %s has no download URL", manifest.Name)
	}

	targetDir := filepath.Join(m.installDir, manifest.Name)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return nil, fmt.Errorf("create plugin dir: %w", err)
	}

	resp, err := m.httpClient.Get(manifest.DownloadURL)
	if err != nil {
		return nil, fmt.Errorf("download plugin: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download returned status %d", resp.StatusCode)
	}

	archivePath := filepath.Join(targetDir, "plugin.zip")
	f, err := os.Create(archivePath)
	if err != nil {
		return nil, fmt.Errorf("create archive: %w", err)
	}
	defer f.Close()

	if _, err := io.Copy(f, resp.Body); err != nil {
		return nil, fmt.Errorf("write archive: %w", err)
	}
	f.Close()

	manifestFile := filepath.Join(targetDir, "manifest.json")
	manifestData, _ := json.MarshalIndent(manifest, "", "  ")
	os.WriteFile(manifestFile, manifestData, 0644)

	m.mu.Lock()
	m.installed[manifest.Name] = manifest
	m.mu.Unlock()

	return &InstallResult{
		Name:    manifest.Name,
		Version: manifest.Version,
		Path:    targetDir,
	}, nil
}

func (m *Manager) InstallByName(name string) (*InstallResult, error) {
	index, err := m.FetchIndex("")
	if err != nil {
		return nil, fmt.Errorf("fetch registry: %w", err)
	}

	for _, p := range index.Plugins {
		if p.Name == name {
			return m.Install(p)
		}
	}
	return nil, fmt.Errorf("plugin %q not found in registry", name)
}

func (m *Manager) Uninstall(name string) error {
	targetDir := filepath.Join(m.installDir, name)
	if err := os.RemoveAll(targetDir); err != nil {
		return fmt.Errorf("remove plugin dir: %w", err)
	}

	m.mu.Lock()
	delete(m.installed, name)
	m.mu.Unlock()
	return nil
}

func (m *Manager) ListInstalled() []PluginManifest {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var result []PluginManifest
	for _, p := range m.installed {
		result = append(result, p)
	}
	return result
}

func (m *Manager) LoadInstalled() error {
	if m.installDir == "" {
		return nil
	}

	entries, err := os.ReadDir(m.installDir)
	if err != nil {
		return nil
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		manifestFile := filepath.Join(m.installDir, entry.Name(), "manifest.json")
		data, err := os.ReadFile(manifestFile)
		if err != nil {
			continue
		}
		var manifest PluginManifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			continue
		}
		m.mu.Lock()
		m.installed[manifest.Name] = manifest
		m.mu.Unlock()
	}
	return nil
}

func (m *Manager) GetInfo(name string) (*PluginManifest, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.installed[name]
	if !ok {
		return nil, false
	}
	return &p, true
}
