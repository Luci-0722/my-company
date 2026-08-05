package api

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestRenderSocialGroupAgentMessageOnlyExposesCachedFilePath(t *testing.T) {
	group := localSocialGroup{ID: "group-1", Name: "创业群"}
	availablePath := filepath.Join(t.TempDir(), "cached-report.pdf")
	available := renderSocialGroupAgentMessage(group, domain.SocialGroupMessage{
		ID: "message-local", SenderName: "董事长",
		Attachments: []domain.SocialAttachment{{
			ID: "attachment-local", Kind: "file", Name: "report.pdf", MediaType: "application/pdf",
			SizeBytes: 1024, Status: domain.SocialAttachmentAvailable, LocalPath: availablePath,
		}},
	})
	if !strings.Contains(available, availablePath) || !strings.Contains(available, `"resource"`) {
		t.Fatalf("本机已有的文件没有向秘书提供 Resource 来源：%s", available)
	}

	remote := renderSocialGroupAgentMessage(group, domain.SocialGroupMessage{
		ID: "message-remote", SenderName: "好友",
		Attachments: []domain.SocialAttachment{{
			ID: "attachment-remote", Kind: "file", Name: "remote.zip", MediaType: "application/zip",
			SizeBytes: 2048, Status: domain.SocialAttachmentRemote,
		}},
	})
	if strings.Contains(remote, `"resource"`) || strings.Contains(remote, "/api/social/attachments") {
		t.Fatalf("未下载的远端文件不应向秘书暴露 Resource 或下载入口：%s", remote)
	}
	if !strings.Contains(remote, "尚未由董事长手动下载") {
		t.Fatalf("未下载文件缺少明确状态：%s", remote)
	}
}

func TestSocialGroupSecretaryContentIncludesCachedImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "image.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			picture.Set(x, y, color.RGBA{R: 40, G: 80, B: 120, A: 255})
		}
	}
	if err := png.Encode(file, picture); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	blocks := socialGroupSecretaryContent(localSocialGroup{ID: "group-1", Name: "图片群"}, domain.SocialGroupMessage{
		ID: "message-image", SenderName: "好友",
		Attachments: []domain.SocialAttachment{{
			ID: "attachment-image", Kind: "image", Name: "image.png", MediaType: "image/png",
			Status: domain.SocialAttachmentAvailable, LocalPath: path,
		}},
	})
	if len(blocks) != 2 || blocks[1].Type != domain.ContentImageURL || !strings.HasPrefix(blocks[1].ImageURL, "data:image/png;base64,") {
		t.Fatalf("秘书没有收到图片视觉内容：%+v", blocks)
	}
}

func TestDownloadedSocialAttachmentNoticeIncludesResourcePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "downloaded", "report.pdf")
	notice := renderDownloadedSocialAttachmentNotice(domain.SocialAttachment{
		ID: "attachment-1", MessageID: "message-1", TargetID: "group-1",
		Kind: "file", Name: "report.pdf", SizeBytes: 2048, LocalPath: path,
	})
	if !strings.HasPrefix(notice, "<system message> ") || !strings.Contains(notice, path) {
		t.Fatalf("下载通知必须直接告诉秘书保存位置：%s", notice)
	}
	if !strings.Contains(notice, `"resource":{"id":"attachment-1","path":`) || !strings.Contains(notice, `"type":"local_file"`) {
		t.Fatalf("下载通知必须携带结构化 Resource：%s", notice)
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

func TestSocialGroupWakeTriggerIsHiddenControlInput(t *testing.T) {
	now := time.Date(2026, 8, 5, 10, 30, 0, 0, time.UTC)
	trigger, source := socialGroupWakeTrigger(
		domain.Conversation{ID: "conversation-1"},
		domain.ConversationAgent{ID: "secretary-1"},
		domain.SocialGroupMessage{ID: "social-message-1", SenderName: "好友"},
		now,
	)
	if !trigger.ContextOnly || trigger.Notice != nil {
		t.Fatalf("唤醒控制输入不得进入可见时间线：%+v", trigger)
	}
	if source.Channel != "social_group" || source.SourceMessageID != "social-message-1" {
		t.Fatalf("唤醒轮次必须保留真实来源：%+v", source)
	}
}

func TestSocialGroupSenderAppearanceUsesMemberSnapshot(t *testing.T) {
	group := localSocialGroup{}
	member := localSocialMember{}
	member.Profile.UserID = "user-2"
	member.Profile.ChairmanAppearance = "chairman-03"
	group.Members = []localSocialMember{member}
	group.Secretaries = []localSocialSecretary{{SecretaryID: "secretary-2", Appearance: "assistant-04"}}
	if got := socialGroupSenderAppearance(group, domain.SocialGroupMessage{SenderKind: "human", SenderID: "user-2"}); got != "chairman-03" {
		t.Fatalf("真人群成员形象 = %q", got)
	}
	if got := socialGroupSenderAppearance(group, domain.SocialGroupMessage{SenderKind: "secretary", SenderID: "secretary-2"}); got != "assistant-04" {
		t.Fatalf("秘书群成员形象 = %q", got)
	}
}

func TestSocialGroupDisplayAttachmentsUsesLocalContentEndpoint(t *testing.T) {
	display := socialGroupDisplayAttachments([]domain.SocialAttachment{{
		ID: "attachment-1", Kind: "image", Status: domain.SocialAttachmentAvailable, LocalPath: "/tmp/image.png",
	}})
	if len(display) != 1 || display[0].ContentURL != "/api/social/attachments/attachment-1/content" {
		t.Fatalf("本机群聊附件缺少可展示地址：%+v", display)
	}
}
