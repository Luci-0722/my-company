package api

import (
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
