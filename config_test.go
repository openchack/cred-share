package main

import (
	"os"
	"strings"
	"testing"
)

func TestDefaultConfigParsesToTheBuiltInDefaults(t *testing.T) {
	c, err := parseConfig(defaultConfig, "config")
	if err != nil {
		t.Fatal(err)
	}
	if c.stores["gh"] != "https://github.com/{user}.keys" || c.stores["gl"] != "https://gitlab.com/{user}.keys" {
		t.Errorf("stores %v", c.stores)
	}
	if c.defaultStore != localStore || len(c.aliases) != 0 || len(c.stores) != 2 {
		t.Errorf("config %+v", c)
	}
}

func TestConfigAddsToTheDefaults(t *testing.T) {
	c, err := parseConfig(`
default_store = "work" # a comment
[stores]
work = 'https://code.example.com/{user}.keys'
[aliases]
"thakku.dev" = "gh:thakku-dev"
`, "config")
	if err != nil {
		t.Fatal(err)
	}
	if c.stores["gh"] == "" || c.stores["work"] != "https://code.example.com/{user}.keys" || c.defaultStore != "work" {
		t.Errorf("config %+v", c)
	}
	if c.aliases["thakku.dev"] != "gh:thakku-dev" {
		t.Errorf("aliases %v", c.aliases)
	}
}

func TestBrokenConfigSaysWhichLine(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"[stores]\ngh = \"https://github.com/keys\"\n", `line 2: store "gh": the URL must have {user} in its path`},
		{"[stores]\ngh = \"http://github.com/{user}.keys\"\n", "line 2: store \"gh\": the URL must start with https://"},
		{"[stores]\ngh = \"https://{user}.example.com/keys\"\n", "line 2"},
		{"[stores]\nlocal = \"https://x.example.com/{user}.keys\"\n", `line 2: "local" is built in and can't be changed`},
		{"# hi\n[store]\n", `line 2: unknown section [store]`},
		{"color = \"blue\"\n", `line 1: unknown setting "color"`},
		{"[stores]\ndefault_store = \"gh\"\n", "line 2: default_store must come before [stores]"},
		{"default_store = \"nope\"\n", `line 1: default_store "nope" is not a store`},
		{"[stores]\ngh = \"https://a.example.com/{user}\"\ngh = \"https://b.example.com/{user}\"\n", `line 3: "gh" is set twice`},
		{"[stores]\ngh = https://github.com/{user}.keys\n", "line 2: put the value in quotes"},
		{"[stores]\ngh = \"https://github.com/{user}.keys\n", "line 2: put the value in quotes"},
		{"[stores]\ngh = \"https://github.com/{user}.keys\" trailing\n", "line 2"},
		{"[stores]\ngh = \"https://github.com/\\{user}.keys\"\n", "line 2"},
		{"[stores]\nno_equals\n", "line 2: want name = \"value\""},
		{"[aliases]\nage1x = \"gh:x\"\n", "line 2: alias"},
		{"[aliases]\nthakku = \"\"\n", "line 2: alias"},
		{"[stores]\n\"gh:x\" = \"https://a.example.com/{user}\"\n", "line 2: store name"},
	} {
		_, err := parseConfig(c.text, "config")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err %v, want %q", c.text, err, c.want)
		}
	}
}

func TestConfigCommand(t *testing.T) {
	home := t.TempDir()
	r := runCLI(t, home, "", "config")
	if r.code != 0 || !strings.Contains(r.stdout, `gh = "https://github.com/{user}.keys"`) || !strings.Contains(r.stderr, "config init") {
		t.Fatalf("config: %+v", r)
	}
	if r := runCLI(t, home, "", "config", "init"); r.code != 0 || !strings.Contains(r.stderr, configPath(home)) {
		t.Fatalf("config init: %+v", r)
	}
	if err := os.WriteFile(configPath(home), []byte("[aliases]\nthakku = \"gh:thakku-dev\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r = runCLI(t, home, "", "config")
	if r.code != 0 || !strings.Contains(r.stdout, `thakku = "gh:thakku-dev"`) || !strings.Contains(r.stdout, `gl = "https://gitlab.com/{user}.keys"`) {
		t.Fatalf("config with an alias: %+v", r)
	}
	if r := runCLI(t, home, "", "config", "edit"); r.code == 0 || !strings.Contains(r.stderr, "usage") {
		t.Fatalf("bad usage: %+v", r)
	}
}

func TestPrintedConfigParsesBack(t *testing.T) {
	c, err := parseConfig("default_store = \"gl\"\n[stores]\nwork = \"https://code.example.com/{user}.keys\"\n[aliases]\nthakku = \"gl:thakku-dev\"\n", "config")
	if err != nil {
		t.Fatal(err)
	}
	again, err := parseConfig(c.String(), "printed")
	if err != nil {
		t.Fatalf("%v in:\n%s", err, c.String())
	}
	if again.String() != c.String() {
		t.Errorf("printed twice differs:\n%s\n%s", c.String(), again.String())
	}
}
