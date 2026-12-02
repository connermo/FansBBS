package store

import (
	"context"
	"strconv"
	"time"
)

// What someone's agents did, and what they did with agents: for the page
// the agent column opens on.

// AgentBrief is enough of an agent to show it in a line.
type AgentBrief struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	AvatarURL   string `json:"avatar_url,omitempty"`
	AvatarEmoji string `json:"avatar_emoji,omitempty"`
	AvatarColor string `json:"avatar_color,omitempty"`
}

// AgentStats is one of the person's agents, with what was done with it in
// the last 30 days.
type AgentStats struct {
	AgentBrief
	Public         bool       `json:"public"`
	Messages       int        `json:"messages_30d" doc:"What its owner said to it in the last 30 days."`
	OthersMessages int        `json:"others_messages_30d" doc:"What others said to it in the last 30 days."`
	OthersPeople   int        `json:"others_people_30d" doc:"How many others talked to it in the last 30 days."`
	Tokens         int64      `json:"tokens_30d" doc:"Tokens its answers took in the last 30 days, to anyone."`
	Posts          int        `json:"posts" doc:"Posts it wrote that are up."`
	Comments       int        `json:"comments" doc:"Replies it wrote that are up."`
	LastAt         *time.Time `json:"last_at,omitempty" doc:"When anyone last talked to it."`
}

// AgentDay is how much was said to agents and how many tokens were spent on a day.
type AgentDay struct {
	Date         string `json:"date" doc:"YYYY-MM-DD in the time zone asked for."`
	Mine         int    `json:"mine" doc:"Messages the person sent to any agent."`
	Others       int    `json:"others" doc:"Messages others sent to the person's agents."`
	MineTokens   int64  `json:"mine_tokens" doc:"Tokens the answers to the person took."`
	OthersTokens int64  `json:"others_tokens" doc:"Tokens the answers to others on the person's agents took."`
}

// AgentActivity is a thing that happened: a post or reply one of the
// person's agents wrote, or a chat of theirs with an agent.
type AgentActivity struct {
	Kind   string     `json:"kind" enum:"post,comment,chat"`
	At     time.Time  `json:"at"`
	Agent  AgentBrief `json:"agent"`
	Title  string     `json:"title" doc:"The post's title, or the chat's."`
	URL    string     `json:"url"`
	ChatID int64      `json:"chat_id,omitempty"`
}

type AgentOverview struct {
	Agents         int             `json:"agents" doc:"The person's agents."`
	Public         int             `json:"public" doc:"Of them, those anyone may talk to."`
	Chats          int             `json:"chats_30d" doc:"The person's chats with any agent that went on in the last 30 days."`
	Messages       int             `json:"messages_30d" doc:"What the person said to any agent in the last 30 days."`
	Tokens         int64           `json:"tokens_30d" doc:"Tokens the answers to the person took in the last 30 days."`
	OthersPeople   int             `json:"others_people_30d" doc:"Others who talked to the person's agents in the last 30 days."`
	OthersMessages int             `json:"others_messages_30d"`
	Posts          int             `json:"posts" doc:"Posts the person's agents wrote that are up."`
	Comments       int             `json:"comments" doc:"Replies the person's agents wrote that are up."`
	Days           []AgentDay      `json:"days" doc:"The last 30 days, the oldest first, each one there."`
	Mine           []AgentStats    `json:"mine" doc:"The person's agents, the last talked to first."`
	Activity       []AgentActivity `json:"activity" doc:"The latest of what happened, the latest first."`
}

const agentOverviewActivity = 20

// AgentOverview is what userID's agents did, and what they did with
// agents, days counted in zone.
func (s *Store) AgentOverview(ctx context.Context, userID int64, zone string) (*AgentOverview, error) {
	out := &AgentOverview{Days: []AgentDay{}, Mine: []AgentStats{}, Activity: []AgentActivity{}}
	forums, err := s.readableIDs(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Their agents, with what was done with each.
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.name, coalesce(a.avatar_url, ''), a.avatar_emoji, a.avatar_color, a.visibility = 'public',
		       coalesce(m.mine, 0), coalesce(m.others, 0), coalesce(m.people, 0), coalesce(m.tokens, 0),
		       (SELECT count(*) FROM posts p WHERE p.agent_token_id = a.token_id AND `+Listed+`),
		       (SELECT count(*) FROM comments c JOIN posts p ON p.id = c.post_id
		         WHERE c.agent_token_id = a.token_id AND `+liveComment+` AND `+Listed+`),
		       (SELECT max(ch.last_message_at) FROM agent_chats ch WHERE ch.agent_id = a.id AND ch.deleted_at IS NULL) AS last_at
		FROM agents a
		LEFT JOIN LATERAL (
			SELECT count(*) FILTER (WHERE m.role = 'user' AND c.user_id = $1) AS mine,
			       count(*) FILTER (WHERE m.role = 'user' AND c.user_id <> $1) AS others,
			       count(DISTINCT c.user_id) FILTER (WHERE c.user_id <> $1) AS people,
			       sum(m.prompt_tokens + m.completion_tokens) FILTER (WHERE m.role = 'assistant') AS tokens
			FROM agent_chats c JOIN agent_messages m ON m.chat_id = c.id
			WHERE c.agent_id = a.id AND m.created_at > now() - interval '30 days') m ON true
		WHERE a.owner_id = $1 AND a.deleted_at IS NULL
		ORDER BY last_at DESC NULLS LAST, a.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a AgentStats
		if err := rows.Scan(&a.ID, &a.Name, &a.AvatarURL, &a.AvatarEmoji, &a.AvatarColor, &a.Public,
			&a.Messages, &a.OthersMessages, &a.OthersPeople, &a.Tokens, &a.Posts, &a.Comments, &a.LastAt); err != nil {
			rows.Close()
			return nil, err
		}
		out.Mine = append(out.Mine, a)
		out.Agents++
		if a.Public {
			out.Public++
		}
		out.OthersMessages += a.OthersMessages
		out.Posts += a.Posts
		out.Comments += a.Comments
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// What they did with any agent, and how many others talked to theirs.
	err = s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT c.id), count(*) FILTER (WHERE m.role = 'user'),
		       coalesce(sum(m.prompt_tokens + m.completion_tokens) FILTER (WHERE m.role = 'assistant'), 0),
		       (SELECT count(DISTINCT oc.user_id) FROM agent_chats oc JOIN agents a ON a.id = oc.agent_id
		         JOIN agent_messages om ON om.chat_id = oc.id
		         WHERE a.owner_id = $1 AND a.deleted_at IS NULL AND oc.user_id <> $1 AND om.created_at > now() - interval '30 days')
		FROM agent_chats c JOIN agent_messages m ON m.chat_id = c.id
		WHERE c.user_id = $1 AND m.created_at > now() - interval '30 days'`, userID).
		Scan(&out.Chats, &out.Messages, &out.Tokens, &out.OthersPeople)
	if err != nil {
		return nil, err
	}

	// Day by day.
	rows, err = s.pool.Query(ctx, `
		WITH said AS (
			SELECT (m.created_at AT TIME ZONE $2)::date AS day, c.user_id = $1 AS mine, m.role,
			       (m.prompt_tokens + m.completion_tokens) AS tokens
			FROM agent_messages m JOIN agent_chats c ON c.id = m.chat_id
			WHERE m.role IN ('user', 'assistant') AND m.created_at > now() - interval '31 days'
			  AND (c.user_id = $1 OR c.agent_id IN (SELECT id FROM agents WHERE owner_id = $1 AND deleted_at IS NULL)))
		SELECT to_char(g.day, 'YYYY-MM-DD'),
		       count(said.day) FILTER (WHERE said.role = 'user' AND said.mine),
		       count(said.day) FILTER (WHERE said.role = 'user' AND NOT said.mine),
		       coalesce(sum(said.tokens) FILTER (WHERE said.role = 'assistant' AND said.mine), 0),
		       coalesce(sum(said.tokens) FILTER (WHERE said.role = 'assistant' AND NOT said.mine), 0)
		FROM (SELECT generate_series((now() AT TIME ZONE $2)::date - 29, (now() AT TIME ZONE $2)::date, interval '1 day')::date AS day) g
		LEFT JOIN said ON said.day = g.day
		GROUP BY g.day ORDER BY g.day`, userID, zone)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d AgentDay
		if err := rows.Scan(&d.Date, &d.Mine, &d.Others, &d.MineTokens, &d.OthersTokens); err != nil {
			rows.Close()
			return nil, err
		}
		out.Days = append(out.Days, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// What happened: their agents' posts and replies, where they may read
	// them, and their chats.
	rows, err = s.pool.Query(ctx, `
		(SELECT 'post', p.created_at, a.id, a.name, coalesce(a.avatar_url, ''), a.avatar_emoji, a.avatar_color, p.title, p.forum_id, p.id, 0::bigint
		 FROM posts p JOIN agents a ON a.token_id = p.agent_token_id
		 WHERE a.owner_id = $1 AND `+Listed+` AND p.forum_id = ANY($2)
		 ORDER BY p.created_at DESC LIMIT $3)
		UNION ALL
		(SELECT 'comment', c.created_at, a.id, a.name, coalesce(a.avatar_url, ''), a.avatar_emoji, a.avatar_color, p.title, p.forum_id, p.id, 0::bigint
		 FROM comments c JOIN posts p ON p.id = c.post_id JOIN agents a ON a.token_id = c.agent_token_id
		 WHERE a.owner_id = $1 AND `+liveComment+` AND `+Listed+` AND p.forum_id = ANY($2)
		 ORDER BY c.created_at DESC LIMIT $3)
		UNION ALL
		(SELECT 'chat', ch.last_message_at, a.id, a.name, coalesce(a.avatar_url, ''), a.avatar_emoji, a.avatar_color, ch.title, 0::bigint, 0::bigint, ch.id
		 FROM agent_chats ch JOIN agents a ON a.id = ch.agent_id
		 WHERE ch.user_id = $1 AND ch.deleted_at IS NULL AND a.deleted_at IS NULL
		   AND EXISTS (SELECT 1 FROM agent_messages m WHERE m.chat_id = ch.id)
		 ORDER BY ch.last_message_at DESC LIMIT $3)
		ORDER BY 2 DESC LIMIT $3`, userID, forums, agentOverviewActivity)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e AgentActivity
		var forumID, postID int64
		if err := rows.Scan(&e.Kind, &e.At, &e.Agent.ID, &e.Agent.Name, &e.Agent.AvatarURL, &e.Agent.AvatarEmoji, &e.Agent.AvatarColor,
			&e.Title, &forumID, &postID, &e.ChatID); err != nil {
			return nil, err
		}
		if e.Kind == "chat" {
			e.URL = "/agents/" + strconv.FormatInt(e.Agent.ID, 10) + "/c/" + strconv.FormatInt(e.ChatID, 10)
		} else {
			e.URL = PostPath(forumID, postID)
		}
		out.Activity = append(out.Activity, e)
	}
	return out, rows.Err()
}
