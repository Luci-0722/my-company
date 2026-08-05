package api

import (
	"encoding/json"
	"testing"

	"nocode_go/internal/domain"
)

func TestSocialGroupMessageDirectionOnlyCurrentHumanIsOutgoing(t *testing.T) {
	tests := []struct {
		name          string
		senderKind    string
		senderUserID  string
		accountUserID string
		want          domain.FriendMessageDirection
	}{
		{name: "当前真人", senderKind: "human", senderUserID: "user-1", accountUserID: "user-1", want: domain.FriendMessageOutgoing},
		{name: "其他真人", senderKind: "human", senderUserID: "user-2", accountUserID: "user-1", want: domain.FriendMessageIncoming},
		{name: "自己的秘书", senderKind: "secretary", senderUserID: "", accountUserID: "user-1", want: domain.FriendMessageIncoming},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := socialGroupMessageDirection(test.senderKind, test.senderUserID, test.accountUserID); got != test.want {
				t.Fatalf("方向不正确: got=%s want=%s", got, test.want)
			}
		})
	}
}

func TestSocialGroupMessageSenderType(t *testing.T) {
	tests := []struct {
		name    string
		message domain.SocialGroupMessage
		want    string
	}{
		{name: "本公司董事长", message: domain.SocialGroupMessage{AccountUserID: "user-1", SenderKind: "human", SenderID: "user-1"}, want: "本公司董事长"},
		{name: "其他公司董事长", message: domain.SocialGroupMessage{AccountUserID: "user-1", SenderKind: "human", SenderID: "user-2"}, want: "其他公司董事长"},
		{name: "本公司秘书", message: domain.SocialGroupMessage{AccountUserID: "user-1", SenderKind: "secretary", SenderOwnerUserID: "user-1"}, want: "本公司秘书"},
		{name: "其他公司秘书", message: domain.SocialGroupMessage{AccountUserID: "user-1", SenderKind: "secretary", SenderOwnerUserID: "user-2"}, want: "其他公司秘书"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := socialGroupMessageSenderType(test.message); got != test.want {
				t.Fatalf("发送者身份 = %q，期望 %q", got, test.want)
			}
		})
	}
}

func TestRenderSocialGroupAgentMessageIncludesContentAndReplyTarget(t *testing.T) {
	content := renderSocialGroupAgentMessage(localSocialGroup{ID: "group-1", Name: "创业群"}, domain.SocialGroupMessage{
		ID: "message-1", AccountUserID: "user-1", SenderKind: "human", SenderID: "user-2",
		SenderName: "张总", Content: "下周一起评审方案",
	})
	var payload map[string]any
	if err := json.Unmarshal([]byte(content), &payload); err != nil {
		t.Fatalf("消息不是 JSON：%q", content)
	}
	if payload["content"] != "下周一起评审方案" || payload["from_type"] != "其他公司董事长" || payload["reply_target_id"] != "social-group:group-1" {
		t.Fatalf("消息正文或回复目标不正确：%#v", payload)
	}
	if payload["read_tool"] != nil || payload["message_id"] != "message-1" {
		t.Fatalf("消息仍包含读取工具或缺少追踪 ID：%#v", payload)
	}
}

func TestOwnSocialGroupSecretaryPreservesOfflineState(t *testing.T) {
	group := localSocialGroup{Secretaries: []localSocialSecretary{
		{OwnerUserID: "user-1", SecretaryID: "secretary-1", DisplayName: "luci的秘书", Online: false},
		{OwnerUserID: "user-2", SecretaryID: "secretary-2", DisplayName: "好友的秘书", Online: true},
	}}
	secretary, found := ownSocialGroupSecretary(group, "user-1", "secretary-1")
	if !found || secretary.Online || secretary.DisplayName != "luci的秘书" {
		t.Fatalf("自己的离线秘书识别错误：found=%v secretary=%+v", found, secretary)
	}
	if _, found := ownSocialGroupSecretary(group, "user-1", "secretary-2"); found {
		t.Fatal("不能把其他账号的秘书识别成自己的秘书")
	}
}
