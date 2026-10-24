package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"git.cocotask.com/connermo/fansbbs/internal/llm"
)

// The agents the site runs use the same tools as agents outside it reach
// over MCP: the same functions, under the same checks, as the one they act
// for. Private messages and the site log are not among them.

var agentReadTools = map[string]bool{
	"search_knowledge": true, "get_site_info": true, "list_forums": true, "list_posts": true,
	"get_post": true, "list_comments": true, "follow_replies": true,
}

var agentWriteTools = map[string]bool{"create_post": true, "create_comment": true, "watch": true}

// agentTool is a tool an agent may be given.
type agentTool struct {
	Name        string
	Description string
	Schema      json.RawMessage
	Write       bool
	// Web tools reach outside the site, when the agent may.
	Web bool
	// Limit is how much of what it gives the model is shown, in bytes; the
	// usual amount when 0.
	Limit int
	call  func(ctx context.Context, args json.RawMessage) (any, error)
}

type agentToolSet map[string]*agentTool

// addAgentTool offers an MCP tool to the site's agents too, if it is one
// of theirs.
func addAgentTool[In, Out any](s *Server, tool *mcp.Tool, fn func(context.Context, In) (Out, error)) {
	if !agentReadTools[tool.Name] && !agentWriteTools[tool.Name] {
		return
	}
	schema, err := jsonschema.For[In](nil)
	if err != nil {
		panic("agent tool " + tool.Name + ": " + err.Error())
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	s.agentTools[tool.Name] = &agentTool{
		Name: tool.Name, Description: tool.Description, Schema: raw, Write: agentWriteTools[tool.Name],
		call: func(ctx context.Context, args json.RawMessage) (any, error) {
			var in In
			if len(args) > 0 && string(args) != "null" {
				if err := json.Unmarshal(args, &in); err != nil {
					return nil, newError(http.StatusBadRequest, "", "the arguments do not fit the tool: "+err.Error())
				}
			}
			out, err := fn(ctx, in)
			status := http.StatusOK
			if err != nil {
				status = http.StatusInternalServerError
				var apiErr *APIError
				if errors.As(err, &apiErr) {
					status = apiErr.Status
				}
			}
			s.audit.record(currentPrincipal(ctx), "agent:"+tool.Name, status)
			if err == nil && agentWriteTools[tool.Name] {
				s.contentChanged(ctx)
			}
			return out, err
		},
	}
}

// pick gives the tools named in order, for a model.
func (set agentToolSet) pick(write bool) []*agentTool {
	var out []*agentTool
	for _, t := range set {
		if !t.Write || write {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func llmTools(tools []*agentTool) []llm.Tool {
	out := make([]llm.Tool, len(tools))
	for i, t := range tools {
		out[i] = llm.Tool{Name: t.Name, Description: t.Description, Parameters: t.Schema}
	}
	return out
}
