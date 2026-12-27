package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mcpLines runs cred-share mcp in home with the given request lines and
// returns the response lines, decoded.
func mcpLines(t *testing.T, home string, lines ...string) []map[string]any {
	t.Helper()
	r := runCLI(t, home, strings.Join(lines, "\n"), "mcp")
	if r.code != 0 {
		t.Fatalf("mcp exited %d: %s", r.code, r.stderr)
	}
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(r.stdout), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not JSON: %q", l)
		}
		out = append(out, m)
	}
	return out
}

func call(id int, tool string, args string) string {
	return `{"jsonrpc":"2.0","id":` + string(rune('0'+id)) + `,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`
}

func errCode(m map[string]any) float64 {
	if e, ok := m["error"].(map[string]any); ok {
		return e["code"].(float64)
	}
	return 0
}

func toolText(m map[string]any) (string, bool) {
	res, _ := m["result"].(map[string]any)
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		return "", false
	}
	isErr, _ := res["isError"].(bool)
	return content[0].(map[string]any)["text"].(string), isErr
}

func TestMCPProtocol(t *testing.T) {
	out := mcpLines(t, t.TempDir(),
		`not json`,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		call(3, "nosuch", `{}`),
		call(4, "public_key", `{"bogus":1}`),
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":"x"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled"}`,
		`{"jsonrpc":"2.0","id":6,"method":"ping"}`,
	)
	if len(out) != 7 {
		t.Fatalf("%d responses, want 7 (none to a notification): %v", len(out), out)
	}
	if errCode(out[0]) != -32700 {
		t.Errorf("bad JSON: %v", out[0])
	}
	if v := out[1]["result"].(map[string]any)["protocolVersion"]; v != mcpVersions[0] {
		t.Errorf("an unknown version gets %v, want %s", v, mcpVersions[0])
	}
	if errCode(out[2]) != -32601 || errCode(out[3]) != -32602 || errCode(out[5]) != -32602 {
		t.Errorf("errors: %v %v %v", out[2], out[3], out[5])
	}
	if text, isErr := toolText(out[4]); !isErr || !strings.Contains(text, "bad arguments") {
		t.Errorf("unknown argument: %q", text)
	}
	if _, ok := out[6]["result"]; !ok {
		t.Errorf("ping: %v", out[6])
	}
}

func TestMCPReceiveAndSendEdgeCases(t *testing.T) {
	home, sender := t.TempDir(), t.TempDir()
	key := publicKey(t, home)
	dir := t.TempDir()
	t.Chdir(dir)
	secretFile := filepath.Join(dir, "creds.json")
	if err := os.WriteFile(secretFile, []byte("hunter2"), 0o600); err != nil {
		t.Fatal(err)
	}
	// send as a file, and as text, from the sender's side.
	out := mcpLines(t, sender,
		call(1, "send", `{"to":"`+key+`","path":"`+filepath.ToSlash(secretFile)+`"}`),
		call(2, "send", `{"to":"`+key+`","path":"`+filepath.ToSlash(secretFile)+`","as_text":true}`),
		call(3, "send", `{"to":"nobody","path":"x"}`),
		call(4, "send", `{"to":"`+key+`","path":"no-such-file"}`),
		call(5, "receive", `{"message":""}`),
	)
	asFile := out[0]["result"].(map[string]any)["structuredContent"].(map[string]any)["message"].(string)
	asText := out[1]["result"].(map[string]any)["structuredContent"].(map[string]any)["message"].(string)
	for i, want := range map[int]string{2: "no saved contact", 3: "no-such-file", 4: "message is required"} {
		if text, isErr := toolText(out[i]); !isErr || !strings.Contains(text, want) {
			t.Errorf("call %d: %q, want an error with %q", i+1, text, want)
		}
	}
	if err := os.Remove(secretFile); err != nil {
		t.Fatal(err)
	}
	// receive: a file defaults to its own name; text needs a path; never overwrite.
	out = mcpLines(t, home,
		call(1, "receive", `{"message":"`+asFile+`"}`),
		call(2, "receive", `{"message":"`+asText+`"}`),
		call(3, "receive", `{"message":"`+asText+`","path":"creds.json"}`),
	)
	if text, isErr := toolText(out[0]); isErr || !strings.Contains(text, `file "creds.json"`) || strings.Contains(text, "hunter2") {
		t.Errorf("file: %q", text)
	}
	if text, isErr := toolText(out[1]); !isErr || !strings.Contains(text, "path is required") {
		t.Errorf("text without a path: %q", text)
	}
	if text, isErr := toolText(out[2]); !isErr || !strings.Contains(text, "already exists") {
		t.Errorf("overwrite: %q", text)
	}
}
