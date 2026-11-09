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
// for. The site's log is not among them.

// agentToolKind is what an owner turns on for their agent to have a tool,
// and whether each call waits for them to confirm it.
type agentToolKind struct {
	kinds   []string
	confirm bool
}

// The kinds are what the agent's settings list: read, and for the owner's
// own chats write, edit, moderate, messages and admin.
var agentToolKinds = map[string]agentToolKind{
	"list_todos":         {kinds: []string{"read"}},
	"get_todo":           {kinds: []string{"read"}},
	"list_todo_labels":   {kinds: []string{"read"}},
	"create_todo":        {kinds: []string{"moderate"}, confirm: true},
	"update_todo":        {kinds: []string{"moderate"}, confirm: true},
	"delete_todo":        {kinds: []string{"moderate"}, confirm: true},
	"act_on_todo":        {kinds: []string{"write", "moderate"}, confirm: true},
	"search_knowledge":   {kinds: []string{"read"}},
	"get_site_info":      {kinds: []string{"read"}},
	"list_forums":        {kinds: []string{"read"}},
	"list_posts":         {kinds: []string{"read"}},
	"get_post":           {kinds: []string{"read"}},
	"list_comments":      {kinds: []string{"read"}},
	"follow_replies":     {kinds: []string{"read"}},
	"create_post":        {kinds: []string{"write"}, confirm: true},
	"create_comment":     {kinds: []string{"write"}, confirm: true},
	"watch":              {kinds: []string{"write"}, confirm: true},
	"update_post":        {kinds: []string{"edit", "moderate"}, confirm: true},
	"delete_post":        {kinds: []string{"edit", "moderate"}, confirm: true},
	"update_comment":     {kinds: []string{"edit", "moderate"}, confirm: true},
	"delete_comment":     {kinds: []string{"edit", "moderate"}, confirm: true},
	"moderate_post":      {kinds: []string{"moderate"}, confirm: true},
	"list_messages":      {kinds: []string{"messages"}},
	"read_messages":      {kinds: []string{"messages"}},
	"send_message":       {kinds: []string{"messages"}, confirm: true},
	"create_forum_group": {kinds: []string{"admin"}, confirm: true},
	"create_forum":       {kinds: []string{"admin"}, confirm: true},
	"update_forum":       {kinds: []string{"admin"}, confirm: true},
}

// agentOwnerKinds are those that act for the owner, so only in their own
// chats, and the scope each needs.
var agentOwnerKinds = map[string][]string{
	"write":    {ScopeWrite},
	"edit":     {ScopeWrite},
	"moderate": {ScopeWrite, ScopeModerate},
	"messages": {ScopeMessages},
	"admin":    {ScopeAdmin},
}

// agentTool is a tool an agent may be given.
type agentTool struct {
	Name        string
	Description string
	Schema      json.RawMessage
	// Kinds are what the owner turns on for the agent to have it.
	Kinds []string
	// Write is a call that waits for the person to confirm it.
	Write bool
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
	kind, ok := agentToolKinds[tool.Name]
	if !ok {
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
		Name: tool.Name, Description: tool.Description, Schema: raw, Kinds: kind.kinds, Write: kind.confirm,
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
			if err == nil && kind.confirm {
				s.contentChanged(ctx)
			}
			return out, err
		},
	}
}

// pick gives, in order, the tools the agent has with these kinds turned
// on, and the web's when it may go there.
func (set agentToolSet) pick(kinds map[string]bool, web bool) []*agentTool {
	var out []*agentTool
	for _, t := range set {
		has := t.Web && web
		for _, k := range t.Kinds {
			has = has || kinds[k]
		}
		if has {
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
