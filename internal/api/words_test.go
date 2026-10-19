package api_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestWatchedWords(t *testing.T) {
	s, _ := newSite(t)
	words := "/api/v1/admin/watched-words"
	s.mod.do("GET", words, nil).want(t, 403, "")
	s.user.do("POST", words, map[string]any{"words": "x", "action": "block"}).want(t, 403, "")

	// Added a batch at a time; a word added again takes the new action.
	added := s.admin.do("POST", words, map[string]any{"words": "赌博\n Casino , 代开发票", "action": "block"}).want(t, 201, "").items()
	if len(added) != 3 {
		t.Fatalf("added %d words, want 3", len(added))
	}
	s.admin.do("POST", words, map[string]any{"words": "代开发票", "action": "review"}).want(t, 201, "")
	s.admin.do("POST", words, map[string]any{"words": "傻瓜,idiot", "action": "censor"}).want(t, 201, "")
	s.admin.do("POST", words, map[string]any{"words": " , ", "action": "censor"}).want(t, 422, "")
	listed := s.admin.do("GET", words, nil).want(t, 200, "").items()
	if len(listed) != 5 {
		t.Fatalf("listed = %v", listed)
	}
	byWord := map[string]map[string]any{}
	for _, it := range listed {
		w := it.(map[string]any)
		byWord[w["word"].(string)] = w
	}
	if byWord["代开发票"]["action"] != "review" || byWord["Casino"]["action"] != "block" {
		t.Errorf("words = %v", byWord)
	}

	// Tried out on a text.
	trial := s.admin.do("POST", words+"/test", map[string]any{"text": "来 casino 玩，你这个傻瓜 Idiot，代开发票"}).want(t, 200, "").body
	if fmt.Sprint(trial["block"]) != "[Casino]" || fmt.Sprint(trial["review"]) != "[代开发票]" || fmt.Sprint(trial["censor"]) != "[idiot 傻瓜]" ||
		trial["text"] != "来 casino 玩，你这个** *****，代开发票" {
		t.Errorf("trial = %v", trial)
	}

	// Writing: refused, covered, or held with the reason shown to moderators.
	post := map[string]any{"forum_id": s.kernel, "title": "t", "body": "欢迎来赌博"}
	s.user.do("POST", "/api/v1/posts", post).want(t, 422, "blocked_words")
	post["body"] = "Classic casinos" // a Latin word is matched whole: casinos is not casino
	s.user.do("POST", "/api/v1/posts", post).want(t, 201, "")
	post["body"] = "你这个傻瓜"
	if made := s.user.do("POST", "/api/v1/posts", post).want(t, 201, "").body; made["body"] != "你这个**" || made["pending"] != false {
		t.Errorf("censored post = %v", made)
	}
	post["title"] = "代开发票"
	post["body"] = "联系我"
	held := s.user.do("POST", "/api/v1/posts", post).want(t, 201, "")
	if held.body["pending"] != true {
		t.Errorf("post with a review word = %v", held.body)
	}
	queue := s.mod.do("GET", "/api/v1/review", nil).want(t, 200, "").items()
	if len(queue) != 1 || queue[0].(map[string]any)["reason"] != "敏感词：代开发票" {
		t.Errorf("review queue = %v", queue)
	}
	s.mod.do("POST", fmt.Sprintf("/api/v1/review/post/%d", held.id()), map[string]any{"action": "approve"}).want(t, 204, "")
	// Staff are not held, but are refused and covered like anyone.
	if made := s.mod.do("POST", "/api/v1/posts", post).want(t, 201, "").body; made["pending"] != false {
		t.Errorf("a moderator's post was held: %v", made)
	}
	s.mod.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "t", "body": "赌博"}).want(t, 422, "blocked_words")

	// Replies and edits too; an edit cannot wait, so a review word refuses it.
	target := held.id()
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", target), map[string]any{"body": "赌博"}).want(t, 422, "blocked_words")
	reply := s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", target), map[string]any{"body": "傻瓜说的"}).want(t, 201, "")
	if reply.body["body"] != "**说的" {
		t.Errorf("reply = %v", reply.body)
	}
	s.user.do("PATCH", fmt.Sprintf("/api/v1/comments/%d", reply.id()), map[string]any{"body": "代开发票"}).want(t, 422, "review_words")
	if edited := s.user.do("PATCH", fmt.Sprintf("/api/v1/comments/%d", reply.id()), map[string]any{"body": "idiot 说的"}).want(t, 200, "").body; edited["body"] != "***** 说的" {
		t.Errorf("edited reply = %v", edited)
	}
	s.user.do("PATCH", fmt.Sprintf("/api/v1/posts/%d", target), map[string]any{"title": "赌博"}).want(t, 422, "blocked_words")

	// Taken off the list, the word is let through; the changes are on record.
	s.admin.do("DELETE", fmt.Sprintf("%s/%d", words, int64(byWord["赌博"]["id"].(float64))), nil).want(t, 204, "")
	s.admin.do("DELETE", fmt.Sprintf("%s/%d", words, int64(byWord["赌博"]["id"].(float64))), nil).want(t, 404, "")
	s.user.do("POST", "/api/v1/posts", map[string]any{"forum_id": s.kernel, "title": "t", "body": "赌博"}).want(t, 201, "")
	var actions []string
	for _, it := range s.admin.do("GET", "/api/v1/admin/actions?action=word.", nil).want(t, 200, "").items() {
		actions = append(actions, it.(map[string]any)["action"].(string))
	}
	if strings.Join(actions, " ") != "word.remove word.add word.add word.add" {
		t.Errorf("word actions = %v", actions)
	}
}
