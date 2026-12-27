package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// cred-share mcp is an MCP server (JSON-RPC 2.0, one message per line, on
// stdin and stdout) for AI agents. Its tools move secrets between files,
// keys and messages, and never return a secret: the agent sees public
// keys, messages, paths and sizes only.

var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const mcpInstructions = `cred-share hands a secret over a chat or email, encrypted to the receiver's public key. These tools never return a secret, and you never need to see one.
To receive: call public_key (one_time: true for a key that opens one message), give the key to the sender, then call receive with their cs1. message and a path: the secret is saved there, readable only by the user. Don't read that file back into the conversation; pass its path to whatever needs it.
To send: write the secret to a file without printing it, then call send with the receiver's public key or saved name and the file's path, and give the receiver the cs1. message it returns.`

type rpcRequest struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func object(props map[string]any, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

var mcpTools = []mcpTool{
	{"public_key", "Get the user's cred-share public key and its fingerprint, to give to whoever will send a secret. With one_time, a new key that opens a single message and is then deleted.",
		object(map[string]any{
			"one_time":     map[string]any{"type": "boolean", "description": "make a one-time key"},
			"post_quantum": map[string]any{"type": "boolean", "description": "with one_time, make the key post-quantum (age1pq1..., 1,959 characters)"},
		})},
	{"receive", "Open a cred-share message (cs1....) and save the secret in it to a file readable only by the user. Returns the path, the kind of secret and its size, never the secret.",
		object(map[string]any{
			"message": str("the cs1. message from the sender"),
			"path":    str("where to save the secret; never over an existing file. Optional for a file secret, which defaults to the sender's file name"),
		}, "message")},
	{"send", "Encrypt the file at path to a receiver's public key or saved name, and return the cs1. message to give them. The file's contents are never returned.",
		object(map[string]any{
			"to":      str("the receiver's public key (age1...) or a saved contact's name"),
			"path":    str("the file holding the secret"),
			"as_text": map[string]any{"type": "boolean", "description": "send the file's contents as a text secret, not as a file"},
		}, "to", "path")},
}

func (a *app) mcp(args []string) int {
	fs := a.flags("mcp")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	r := a.reader()
	for {
		line, err := r.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			if code := a.mcpHandle(line); code != 0 {
				return code
			}
		}
		if errors.Is(err, io.EOF) {
			return 0
		}
		if err != nil {
			return a.fail("reading a request: %v", err)
		}
	}
}

func (a *app) mcpHandle(line []byte) int {
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		return a.mcpReply(json.RawMessage("null"), nil, &rpcError{-32700, "parse error"})
	}
	if len(req.ID) == 0 {
		return 0 // a notification, such as notifications/initialized
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		v := mcpVersions[0]
		if slices.Contains(mcpVersions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return a.mcpReply(req.ID, map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "cred-share", "version": version},
			"instructions":    mcpInstructions,
		}, nil)
	case "ping":
		return a.mcpReply(req.ID, map[string]any{}, nil)
	case "tools/list":
		return a.mcpReply(req.ID, map[string]any{"tools": mcpTools}, nil)
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return a.mcpReply(req.ID, nil, &rpcError{-32602, "invalid params"})
		}
		if len(p.Arguments) == 0 {
			p.Arguments = json.RawMessage("{}")
		}
		text, structured, err := a.mcpCall(p.Name, p.Arguments)
		if errors.Is(err, errUnknownTool) {
			return a.mcpReply(req.ID, nil, &rpcError{-32602, err.Error()})
		}
		res := map[string]any{}
		if err != nil {
			res["content"] = []map[string]any{{"type": "text", "text": "Error: " + err.Error()}}
			res["isError"] = true
		} else {
			res["content"] = []map[string]any{{"type": "text", "text": text}}
			res["structuredContent"] = structured
		}
		return a.mcpReply(req.ID, res, nil)
	}
	return a.mcpReply(req.ID, nil, &rpcError{-32601, "method not found: " + req.Method})
}

func (a *app) mcpReply(id json.RawMessage, result any, rerr *rpcError) int {
	resp := map[string]any{"jsonrpc": "2.0", "id": id}
	if rerr != nil {
		resp["error"] = rerr
	} else {
		resp["result"] = result
	}
	b, err := json.Marshal(resp)
	if err != nil {
		return a.fail("encoding a response: %v", err)
	}
	return a.emit(append(b, '\n'))
}

var errUnknownTool = errors.New("unknown tool")

// mcpCall runs a tool. Its text and structured results never hold a secret.
func (a *app) mcpCall(name string, raw json.RawMessage) (string, map[string]any, error) {
	dec := func(v any) error {
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.DisallowUnknownFields()
		if err := d.Decode(v); err != nil {
			return fmt.Errorf("bad arguments: %w", err)
		}
		return nil
	}
	switch name {
	case "public_key":
		var in struct {
			OneTime     bool `json:"one_time"`
			PostQuantum bool `json:"post_quantum"`
		}
		if err := dec(&in); err != nil {
			return "", nil, err
		}
		if in.PostQuantum && !in.OneTime {
			return "", nil, errors.New("post_quantum is for a one-time key; set one_time too")
		}
		return a.mcpPublicKey(in.OneTime, in.PostQuantum)
	case "receive":
		var in struct{ Message, Path string }
		if err := dec(&in); err != nil {
			return "", nil, err
		}
		return a.mcpReceive(in.Message, in.Path)
	case "send":
		var in struct {
			To, Path string
			AsText   bool `json:"as_text"`
		}
		if err := dec(&in); err != nil {
			return "", nil, err
		}
		return a.mcpSend(in.To, in.Path, in.AsText)
	}
	return "", nil, fmt.Errorf("%w %q", errUnknownTool, name)
}

func (a *app) mcpPublicKey(oneTime, pq bool) (string, map[string]any, error) {
	var id *identity
	var err error
	kind := "Your public key"
	if oneTime {
		id, err = newOnceKey(a.home, pq)
		kind = "A one-time public key (it opens one message, then is deleted)"
	} else {
		id, _, err = loadOrGenerateIdentity(a.home)
	}
	if err != nil {
		return "", nil, err
	}
	key := id.Public
	fp := Fingerprint(key)
	text := fmt.Sprintf("%s:\n%s\nFingerprint: %s. Give the key to the sender; the user should confirm the fingerprint with them by phone or in person.", kind, key, fp)
	return text, map[string]any{"public_key": key, "fingerprint": fp, "one_time": oneTime}, nil
}

func (a *app) mcpReceive(msg, path string) (string, map[string]any, error) {
	if strings.TrimSpace(msg) == "" {
		return "", nil, errors.New("message is required")
	}
	id, err := loadIdentity(a.home)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", nil, err
	}
	p, used, err := a.open(id, msg)
	if err != nil {
		return "", nil, err
	}
	if path == "" {
		if p.Type != typeFile {
			return "", nil, errors.New("path is required for a text secret: say where to save it")
		}
		path = SafeFileName(p.Name)
	}
	if err := WriteNewFile(path, p.Data); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", nil, fmt.Errorf("%s already exists; not overwriting it. Choose another path", path)
		}
		return "", nil, err
	}
	if err := used(); err != nil {
		return "", nil, err
	}
	abs, _ := filepath.Abs(path)
	what := "text secret"
	if p.Type == typeFile {
		what = fmt.Sprintf("file %q", p.Name)
	}
	text := fmt.Sprintf("Saved the %s to %s (%d bytes, readable only by the user). Pass the path to what needs it; don't print the file.", what, path, len(p.Data))
	return text, map[string]any{"path": abs, "type": p.Type, "name": p.Name, "size": len(p.Data)}, nil
}

func (a *app) mcpSend(to, path string, asText bool) (string, map[string]any, error) {
	key, name, err := resolveRecipient(a.home, to)
	if err != nil {
		return "", nil, err
	}
	data, err := os.ReadFile(path) // #nosec G304 -- the agent names the user's own file to send
	if err != nil {
		return "", nil, err
	}
	p := Payload{Type: typeFile, Name: filepath.Base(path), Data: data}
	if asText {
		p = Payload{Type: typeText, Data: data}
	}
	msg, err := Seal(key, p)
	if err != nil {
		return "", nil, err
	}
	fp := Fingerprint(key)
	who := "the receiver"
	if name != "" {
		who = name
	}
	text := fmt.Sprintf("Send this message to %s:\n%s\nReceiver key fingerprint: %s", who, msg, fp)
	return text, map[string]any{"message": msg, "fingerprint": fp, "to": name}, nil
}

// resolveRecipient takes a public key, or a saved contact's name, and
// returns the key (and the name, for a contact).
func resolveRecipient(home, to string) (key, name string, err error) {
	key = strings.TrimSpace(to)
	if key == "" {
		return "", "", errors.New("the receiver's public key or saved name is required")
	}
	if validContactName(key) == nil {
		contacts, err := loadContacts(home)
		if err != nil {
			return "", "", fmt.Errorf("reading saved contacts: %w", err)
		}
		c, ok := findContact(contacts, key)
		if !ok {
			return "", "", fmt.Errorf("no saved contact %q; give their public key (age1...)", key)
		}
		name, key = c.Name, c.Key
	}
	if _, key, err = parseRecipient(key); err != nil {
		return "", "", fmt.Errorf("invalid public key: %w", err)
	}
	return key, name, nil
}
