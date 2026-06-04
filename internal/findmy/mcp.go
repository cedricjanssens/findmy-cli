package findmy

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
)

// ServeMCP runs an MCP (Model Context Protocol) server over stdio.
// It exposes findmy_people, findmy_person, findmy_devices as tools.
// If the daemon is running, tool calls are delegated to it so the MCP
// server process itself needs no TCC grants.
func ServeMCP() error {
	scanner := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg mcpMsg
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		// Notifications have no id — ignore them
		if msg.ID == nil {
			continue
		}
		resp := mcpHandle(msg)
		enc.Encode(resp)
	}
	return scanner.Err()
}

type mcpMsg struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method,omitempty"`
	Params  json.RawMessage  `json:"params,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *mcpErr          `json:"error,omitempty"`
}

type mcpErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func mcpHandle(req mcpMsg) mcpMsg {
	resp := mcpMsg{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		resp.Result = mustMarshal(map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "findmy", "version": "1.0"},
		})
	case "tools/list":
		resp.Result = mustMarshal(map[string]any{"tools": mcpTools()})
	case "tools/call":
		result, err := mcpCall(req.Params)
		if err != nil {
			resp.Error = err
		} else {
			resp.Result = result
		}
	default:
		resp.Error = &mcpErr{Code: -32601, Message: "method not found: " + req.Method}
	}
	return resp
}

func mcpTools() []map[string]any {
	return []map[string]any{
		{
			"name":        "findmy_people",
			"description": "List all people shared in Apple FindMy with their current location and staleness.",
			"inputSchema": map[string]any{
				"type": "object", "properties": map[string]any{},
			},
		},
		{
			"name":        "findmy_person",
			"description": "Get location details for a specific person in Apple FindMy (name or email, case-insensitive).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "Name or email to look up (case-insensitive substring match).",
					},
					"zoom": map[string]any{
						"type":        "boolean",
						"description": "Fetch precise street address by clicking into the detail pane.",
					},
				},
				"required": []string{"name"},
			},
		},
		{
			"name":        "findmy_devices",
			"description": "List all Apple devices tracked in Find My.",
			"inputSchema": map[string]any{
				"type": "object", "properties": map[string]any{},
			},
		},
	}
}

func mcpCall(rawParams json.RawMessage) (json.RawMessage, *mcpErr) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &p); err != nil {
		return nil, &mcpErr{Code: -32602, Message: "invalid params"}
	}

	const tmp = "/tmp/findmy-cli"
	os.MkdirAll(tmp, 0o755)
	useDaemon := DaemonRunning()

	var (
		text    string
		callErr error
	)

	switch p.Name {
	case "findmy_people":
		var people []Person
		if useDaemon {
			raw, err := CallDaemon("people", struct{}{})
			if err == nil {
				err = json.Unmarshal(raw, &people)
			}
			callErr = err
		} else {
			people, callErr = FetchPeople(tmp, false)
		}
		if callErr == nil {
			b, _ := json.MarshalIndent(people, "", "  ")
			text = string(b)
		}

	case "findmy_person":
		var args struct {
			Name string `json:"name"`
			Zoom bool   `json:"zoom"`
		}
		if err := json.Unmarshal(p.Arguments, &args); err != nil || args.Name == "" {
			return nil, &mcpErr{Code: -32602, Message: "argument \"name\" is required"}
		}
		var person *Person
		if useDaemon {
			raw, err := CallDaemon("person", args)
			if err == nil {
				err = json.Unmarshal(raw, &person)
			}
			callErr = err
		} else {
			person, callErr = FetchPerson(args.Name, args.Zoom, tmp, false)
		}
		if callErr == nil {
			b, _ := json.MarshalIndent(person, "", "  ")
			text = string(b)
		}

	case "findmy_devices":
		var devices []Device
		if useDaemon {
			raw, err := CallDaemon("devices", struct{}{})
			if err == nil {
				err = json.Unmarshal(raw, &devices)
			}
			callErr = err
		} else {
			devices, callErr = FetchDevices(tmp)
		}
		if callErr == nil {
			b, _ := json.MarshalIndent(devices, "", "  ")
			text = string(b)
		}

	default:
		return nil, &mcpErr{Code: -32602, Message: "unknown tool: " + p.Name}
	}

	if callErr != nil {
		return mustMarshal(map[string]any{
			"content": []map[string]any{{"type": "text", "text": "Error: " + callErr.Error()}},
			"isError": true,
		}), nil
	}
	return mustMarshal(map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	}), nil
}

func mustMarshal(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
