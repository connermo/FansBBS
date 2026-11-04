package api

import "testing"

func TestPostImage(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"![封面](/media/abc.jpg)\n正文", "/media/abc.jpg"},
		{"\n![图](https://example.com/a.jpg \"标题\")", "https://example.com/a.jpg"},
		{"正文\n![图](https://example.com/a.jpg)", ""},
		{"![图](javascript:alert)", ""},
		{"![图](//example.com/a.jpg)", ""},
		{"普通正文", ""},
	} {
		if got := postImage(tc.body); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.body, got, tc.want)
		}
	}
}
