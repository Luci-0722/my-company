package api

import (
	"net/http"
	"testing"
)

func TestSocialProxyPathDeniesAdministrativeLocalAPIs(t *testing.T) {
	for _, path := range []string{
		"/settings/company",
		"/permissions/permission-1/approve",
		"/project-files",
		"/companies/company-1/admin-secrets",
	} {
		if remote, ok := socialProxyPath(http.MethodGet, path); ok {
			t.Fatalf("不应代理管理能力 %q -> %q", path, remote)
		}
	}
}

func TestSocialProxyPathAllowsFriendEndpoints(t *testing.T) {
	cases := []struct {
		method string
		local  string
		remote string
	}{
		{http.MethodGet, "/friend-candidates", "/v1/friend-candidates"},
		{http.MethodGet, "/friend-requests", "/v1/friend-requests"},
		{http.MethodPost, "/friend-requests/request-1/accept", "/v1/friend-requests/request-1/accept"},
		{http.MethodDelete, "/friends/user-1", "/v1/friends/user-1"},
	}
	for _, testCase := range cases {
		remote, ok := socialProxyPath(testCase.method, testCase.local)
		if !ok || remote != testCase.remote {
			t.Fatalf("%s %s -> %q, %v", testCase.method, testCase.local, remote, ok)
		}
	}
}

func TestSocialProxyPathAllowsManagedCompanySummary(t *testing.T) {
	remote, ok := socialProxyPath(http.MethodGet, "/companies")
	if !ok || remote != "/v1/companies" {
		t.Fatalf("GET /companies -> %q, %v", remote, ok)
	}
}

func TestSocialProxyPathAllowsGroupEndpoints(t *testing.T) {
	cases := []struct{ method, local, remote string }{
		{http.MethodGet, "/groups", "/v1/social-groups"},
		{http.MethodPost, "/groups", "/v1/social-groups"},
		{http.MethodGet, "/groups/group-1", "/v1/social-groups/group-1"},
		{http.MethodPatch, "/groups/group-1", "/v1/social-groups/group-1"},
		{http.MethodPost, "/groups/group-1/invitations", "/v1/social-groups/group-1/invitations"},
		{http.MethodDelete, "/groups/group-1/secretary", "/v1/social-groups/group-1/secretary"},
		{http.MethodPost, "/group-invitations/invite-1/accept", "/v1/social-group-invitations/invite-1/accept"},
	}
	for _, testCase := range cases {
		remote, ok := socialProxyPath(testCase.method, testCase.local)
		if !ok || remote != testCase.remote {
			t.Fatalf("%s %s -> %q, %v", testCase.method, testCase.local, remote, ok)
		}
	}
}

func TestSocialProxyPathAllowsSecretaryPresence(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		remote, ok := socialProxyPath(method, "/secretary-presence")
		if !ok || remote != "/v1/me/secretary-presence" {
			t.Fatalf("%s /secretary-presence -> %q, %v", method, remote, ok)
		}
	}
}

func TestSocialProxyPathAllowsBusinessCircleEndpoints(t *testing.T) {
	cases := []struct{ method, local, remote string }{
		{http.MethodGet, "/business-circle/posts", "/v1/business-circle/posts"},
		{http.MethodPost, "/business-circle/posts", "/v1/business-circle/posts"},
		{http.MethodGet, "/business-circle/posts/post-1", "/v1/business-circle/posts/post-1"},
		{http.MethodDelete, "/business-circle/posts/post-1", "/v1/business-circle/posts/post-1"},
		{http.MethodPost, "/business-circle/posts/post-1/comments", "/v1/business-circle/posts/post-1/comments"},
		{http.MethodDelete, "/business-circle/comments/comment-1", "/v1/business-circle/comments/comment-1"},
		{http.MethodPut, "/business-circle/reactions/comment/comment-1", "/v1/business-circle/reactions/comment/comment-1"},
		{http.MethodGet, "/business-circle/images/image-1/content", "/v1/business-circle/images/image-1/content"},
	}
	for _, testCase := range cases {
		remote, ok := socialProxyPath(testCase.method, testCase.local)
		if !ok || remote != testCase.remote {
			t.Fatalf("%s %s -> %q, %v", testCase.method, testCase.local, remote, ok)
		}
	}
}
