package api

import (
	"strings"
	"testing"
)

func TestExcerptOf(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"plain", "第一段。\n\n第二段。", "第一段。 第二段。"},
		{"heading and emphasis", "## 环境\n\n树莓派 4，**64 位**系统。", "环境 树莓派 4，64 位系统。"},
		{"list and task", "- 第一项\n- [x] 已验证\n1. 步骤", "第一项 已验证 步骤"},
		{"link and image", "见[文档](https://example.com)。\n\n![图](/media/a.png)\n\n<img src=\"/media/b.png\" width=\"50%\">", "见文档。"},
		{"code fence", "运行：\n\n```sh\nuname -m\n```", "运行： uname -m"},
		{"table", "| 架构 | 位数 |\n| --- | --- |\n| aarch64 | 64 |", "架构 位数 aarch64 64"},
		{"underscore", "用 _斜体_ 和 __粗体__，但 io_uring 和 `enable_psr` 不变。", "用 斜体 和 粗体，但 io_uring 和 enable_psr 不变。"},
		{"quote", "> 引用的话\n\n正文", "引用的话 正文"},
		{"empty", "![图](/media/a.png)", ""},
	}
	for _, c := range cases {
		if got := excerptOf(c.body); got != c.want {
			t.Errorf("%s: excerptOf = %q, want %q", c.name, got, c.want)
		}
	}
	long := excerptOf(strings.Repeat("长", 5000))
	if r := []rune(long); len(r) != excerptRunes+1 || r[len(r)-1] != '…' {
		t.Errorf("long body: %d runes, want %d and an ellipsis", len(r), excerptRunes)
	}
}
