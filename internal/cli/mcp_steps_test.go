package cli

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cucumber/godog"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

// mcpResponse is one JSON-RPC response from cred-share mcp.
type mcpResponse struct {
	ID     int             `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// mcpSession runs cred-share mcp as p, sending initialize and then each
// request, numbered from 2, and keeps the responses by id.
func (w *world) mcpSession(p *person, requests ...map[string]any) error {
	lines := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
	}
	for i, r := range requests {
		r["jsonrpc"], r["id"] = "2.0", i+2
		b, err := json.Marshal(r)
		if err != nil {
			return err
		}
		lines = append(lines, string(b))
	}
	r := w.run(p, strings.Join(lines, "\n")+"\n", "mcp")
	if r.code != 0 {
		return fmt.Errorf("cred-share mcp exited %d: %s", r.code, r.stderr)
	}
	w.mcp = map[int]mcpResponse{}
	for _, line := range strings.Split(strings.TrimSpace(r.stdout), "\n") {
		var resp mcpResponse
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			return fmt.Errorf("not JSON-RPC: %q", line)
		}
		w.mcp[resp.ID] = resp
	}
	if init, ok := w.mcp[1]; !ok || init.Error != nil || !strings.Contains(string(init.Result), `"tools"`) {
		return fmt.Errorf("initialize failed: %+v", init)
	}
	return nil
}

func (w *world) callTool(p *person, name string, args map[string]any, extra ...map[string]any) error {
	reqs := append([]map[string]any{{"method": "tools/call", "params": map[string]any{"name": name, "arguments": args}}}, extra...)
	return w.mcpSession(p, reqs...)
}

// toolResult is the text and structured content of call 2's result.
func (w *world) toolResult() (text string, isError bool, err error) {
	resp, ok := w.mcp[2]
	if !ok || resp.Error != nil {
		return "", false, fmt.Errorf("no result: %+v", resp)
	}
	var res struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(resp.Result, &res); err != nil {
		return "", false, err
	}
	for _, c := range res.Content {
		text += c.Text + "\n"
	}
	return text, res.IsError, nil
}

func (w *world) agentListsTools() error {
	return w.mcpSession(w.receiver, map[string]any{"method": "tools/list"})
}

func (w *world) toolsAre(list string) error {
	var res struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(w.mcp[2].Result, &res); err != nil {
		return err
	}
	var names []string
	for _, t := range res.Tools {
		if t.Description == "" || len(t.InputSchema) == 0 {
			return fmt.Errorf("tool %s has no description or schema", t.Name)
		}
		names = append(names, t.Name)
	}
	if got := strings.Join(names, ", "); got != list {
		return fmt.Errorf("the tools are %q, want %q", got, list)
	}
	return nil
}

func (w *world) agentCallsPublicKey() error {
	return w.callTool(w.receiver, "public_key", map[string]any{})
}

func (w *world) agentCallsPublicKeyOnce() error {
	return w.callTool(w.receiver, "public_key", map[string]any{"one_time": true})
}

func (w *world) resultHoldsKey() error {
	text, _, err := w.toolResult()
	if err != nil {
		return err
	}
	id, err := keyring.Load(w.receiver.home)
	if err != nil {
		return err
	}
	key := id.Public
	if !strings.Contains(text, key) || !strings.Contains(text, keyring.Fingerprint(key)) {
		return fmt.Errorf("the result doesn't hold the key %s and its fingerprint: %s", key, text)
	}
	return nil
}

func (w *world) resultHoldsOtherKey() error {
	text, _, err := w.toolResult()
	if err != nil {
		return err
	}
	if !strings.Contains(text, "age1") {
		return fmt.Errorf("no public key: %s", text)
	}
	if id, err := keyring.Load(w.receiver.home); err == nil && strings.Contains(text, id.Public) {
		return fmt.Errorf("the one-time key is the everyday key")
	}
	return nil
}

func (w *world) agentReceives(path string) error {
	return w.callTool(w.receiver, "receive", map[string]any{"message": w.msg, "path": path})
}

func (w *world) agentReceivesMessage(msg, path string) error {
	return w.callTool(w.receiver, "receive", map[string]any{"message": msg, "path": path}, map[string]any{"method": "ping"})
}

func (w *world) resultSays(a, b, c string) error {
	text, isErr, err := w.toolResult()
	if err != nil {
		return err
	}
	for _, s := range []string{a, b, c} {
		if isErr || !strings.Contains(text, s) {
			return fmt.Errorf("the result doesn't say %q: %s", s, text)
		}
	}
	return nil
}

func (w *world) resultLacks(s string) error {
	if raw := fmt.Sprint(w.last.stdout, w.last.stderr); strings.Contains(raw, s) {
		return fmt.Errorf("the server's output holds %q", s)
	}
	return nil
}

func (w *world) agentSends(to, file string) error {
	if err := w.callTool(w.sender, "send", map[string]any{"to": to, "path": filepath.Join(w.sender.dir, file)}); err != nil {
		return err
	}
	var res struct {
		Structured struct {
			Message string `json:"message"`
		} `json:"structuredContent"`
	}
	if err := json.Unmarshal(w.mcp[2].Result, &res); err != nil {
		return err
	}
	w.msg = res.Structured.Message
	return nil
}

func (w *world) resultHoldsMessage(prefix string) error {
	text, isErr, err := w.toolResult()
	if err != nil {
		return err
	}
	if isErr || !strings.HasPrefix(w.msg, prefix) || !strings.Contains(text, w.msg) || !strings.Contains(text, keyring.Fingerprint(w.key)) {
		return fmt.Errorf("the result doesn't hold the message and fingerprint: %s", text)
	}
	return nil
}

func (w *world) resultIsError(s string) error {
	text, isErr, err := w.toolResult()
	if err != nil {
		return err
	}
	if !isErr || !strings.Contains(text, s) {
		return fmt.Errorf("the result isn't an error saying %q: %s", s, text)
	}
	return nil
}

func (w *world) serverStillRunning() error {
	if resp, ok := w.mcp[3]; !ok || resp.Error != nil {
		return fmt.Errorf("no answer to a ping after the failed call")
	}
	return nil
}

func initMCPSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the receiver's agent lists the tools$`, w.agentListsTools)
	sc.Step(`^the tools are "([^"]*)"$`, w.toolsAre)
	sc.Step(`^the receiver's agent calls "public_key"$`, w.agentCallsPublicKey)
	sc.Step(`^the receiver's agent calls "public_key" for a one-time key$`, w.agentCallsPublicKeyOnce)
	sc.Step(`^the result holds the receiver's public key and fingerprint$`, w.resultHoldsKey)
	sc.Step(`^the result holds a public key that isn't the receiver's everyday key$`, w.resultHoldsOtherKey)
	sc.Step(`^the receiver's agent calls "receive" with the message and the path "([^"]*)"$`, w.agentReceives)
	sc.Step(`^the receiver's agent calls "receive" with the message "([^"]*)" and the path "([^"]*)"$`, w.agentReceivesMessage)
	sc.Step(`^the result says "([^"]*)", "([^"]*)" and "([^"]*)"$`, w.resultSays)
	sc.Step(`^the result does not contain "([^"]*)"$`, w.resultLacks)
	sc.Step(`^the sender's agent calls "send" to "([^"]*)" with the file "([^"]*)"$`, w.agentSends)
	sc.Step(`^the result holds a "([^"]*)" message and the receiver's fingerprint$`, w.resultHoldsMessage)
	sc.Step(`^the result is an error saying "([^"]*)"$`, w.resultIsError)
	sc.Step(`^the server is still running$`, w.serverStillRunning)
}
