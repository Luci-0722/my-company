package api

import "testing"

func TestNormalizeAutomaticTeamName(t *testing.T) {
	name, err := normalizeAutomaticTeamName("  “登录体验优化”\n这里是解释  ")
	if err != nil {
		t.Fatal(err)
	}
	if name != "登录体验优化" {
		t.Fatalf("name = %q", name)
	}

	longName, err := normalizeAutomaticTeamName("这是一个超过二十个字符而且带有很多无关修饰的团队名称")
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(longName)) != 20 {
		t.Fatalf("long name rune length = %d, want 20", len([]rune(longName)))
	}
}
