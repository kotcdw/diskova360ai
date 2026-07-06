package skills

import (
	"os"
	"path/filepath"
	"testing"
)

type testSkill struct {
	name        string
	description string
}

func (s *testSkill) Name() string                          { return s.name }
func (s *testSkill) Description() string                   { return s.description }
func (s *testSkill) Execute(args map[string]interface{}) (string, error) {
	return "executed " + s.name, nil
}

func TestNewManager(t *testing.T) {
	m := NewManager("")
	if m == nil {
		t.Fatal("expected non-nil manager")
	}
	if len(m.List()) != 0 {
		t.Errorf("expected empty, got %v", m.List())
	}
}

func TestRegisterAndGet(t *testing.T) {
	m := NewManager("")
	skill := &testSkill{name: "test", description: "a test skill"}
	m.Register("test", skill)

	got, ok := m.Get("test")
	if !ok {
		t.Fatal("expected to find skill")
	}
	if got.Name() != "test" {
		t.Errorf("expected 'test', got %s", got.Name())
	}
}

func TestGetUnknown(t *testing.T) {
	m := NewManager("")
	_, ok := m.Get("nonexistent")
	if ok {
		t.Fatal("expected not found")
	}
}

func TestList(t *testing.T) {
	m := NewManager("")
	m.Register("a", &testSkill{name: "a"})
	m.Register("b", &testSkill{name: "b"})
	names := m.List()
	if len(names) != 2 {
		t.Fatalf("expected 2 skills, got %d", len(names))
	}
}

func TestGoPlugin(t *testing.T) {
	executed := false
	p := NewGoPlugin("plugin1", "test plugin", func(args map[string]interface{}) (string, error) {
		executed = true
		return "plugin result", nil
	})
	if p.Name() != "plugin1" {
		t.Errorf("expected plugin1, got %s", p.Name())
	}
	result, err := p.Execute(nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != "plugin result" {
		t.Errorf("expected 'plugin result', got %s", result)
	}
	if !executed {
		t.Error("expected execute function to be called")
	}
}

func TestGoPluginNoFn(t *testing.T) {
	p := NewGoPlugin("broken", "no fn", nil)
	_, err := p.Execute(nil)
	if err == nil {
		t.Fatal("expected error for nil execute function")
	}
}

func TestStaticSkill(t *testing.T) {
	s := &staticSkill{name: "greet", description: "greets", prompt: "Hello!"}
	if s.Name() != "greet" {
		t.Errorf("expected greet, got %s", s.Name())
	}
	if s.Description() != "greets" {
		t.Errorf("expected greets, got %s", s.Description())
	}
	result, err := s.Execute(nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != "Hello!" {
		t.Errorf("expected 'Hello!', got %s", result)
	}
}

func TestSlashHandler(t *testing.T) {
	m := NewManager("")
	m.Register("echo", &testSkill{name: "echo"})

	result, err := m.SlashHandler("/echo")
	if err != nil {
		t.Fatal(err)
	}
	if result != "executed echo" {
		t.Errorf("expected 'executed echo', got %s", result)
	}
}

func TestSlashHandlerWithArgs(t *testing.T) {
	m := NewManager("")
	m.Register("greet", &GoPlugin{
		name: "greet",
		execFn: func(args map[string]interface{}) (string, error) {
			return "Hello, " + args["name"].(string), nil
		},
	})

	result, err := m.SlashHandler("/greet name=world")
	if err != nil {
		t.Fatal(err)
	}
	if result != "Hello, world" {
		t.Errorf("expected 'Hello, world', got %s", result)
	}
}

func TestSlashHandlerUnknown(t *testing.T) {
	m := NewManager("")
	_, err := m.SlashHandler("/unknown")
	if err == nil {
		t.Fatal("expected error for unknown skill")
	}
}

func TestSlashHandlerEmpty(t *testing.T) {
	m := NewManager("")
	_, err := m.SlashHandler("")
	if err == nil {
		t.Fatal("expected error for empty command")
	}
}

func TestLoadAllNoDir(t *testing.T) {
	m := NewManager("")
	if err := m.LoadAll(); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAllFromDir(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "my-skill")
	os.MkdirAll(skillDir, 0755)
	os.WriteFile(filepath.Join(skillDir, "skill.json"), []byte(`{
		"name": "my-skill",
		"description": "test skill",
		"prompt": "skill prompt"
	}`), 0644)

	m := NewManager(dir)
	if err := m.LoadAll(); err != nil {
		t.Fatal(err)
	}
	names := m.List()
	if len(names) != 1 {
		t.Fatalf("expected 1 skill, got %d", len(names))
	}
	if names[0] != "my-skill" {
		t.Errorf("expected 'my-skill', got %s", names[0])
	}

	skill, ok := m.Get("my-skill")
	if !ok {
		t.Fatal("expected to find skill")
	}
	result, err := skill.Execute(nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != "skill prompt" {
		t.Errorf("expected 'skill prompt', got %s", result)
	}
}

func TestLoadAllSkipsInvalid(t *testing.T) {
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "bad-skill")
	os.MkdirAll(skillDir, 0755)
	os.WriteFile(filepath.Join(skillDir, "skill.json"), []byte(`{"name":""}`), 0644)

	m := NewManager(dir)
	m.LoadAll()
	if len(m.List()) != 0 {
		t.Errorf("expected 0 skills for invalid skill.json")
	}
}

func TestLoadAllSkipsNoSkillFile(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "empty-dir"), 0755)

	m := NewManager(dir)
	m.LoadAll()
	if len(m.List()) != 0 {
		t.Errorf("expected 0 skills for dir without skill.json")
	}
}

func TestLoadAllNonexistentDir(t *testing.T) {
	m := NewManager("/nonexistent/path")
	if err := m.LoadAll(); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrency(t *testing.T) {
	m := NewManager("")
	done := make(chan bool)
	go func() {
		for i := 0; i < 100; i++ {
			m.Register("skill", &testSkill{name: "skill"})
			m.Get("skill")
			m.List()
		}
		done <- true
	}()
	go func() {
		for i := 0; i < 100; i++ {
			m.Register("skill", &testSkill{name: "skill"})
			m.Get("skill")
			m.List()
		}
		done <- true
	}()
	<-done
	<-done
}
