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
		"/visitor/companies/company-1/employees/employee-1/configuration",
	} {
		if remote, ok := socialProxyPath(http.MethodGet, path); ok {
			t.Fatalf("不应代理管理能力 %q -> %q", path, remote)
		}
	}
}

func TestSocialProxyPathAllowsOnlyVisitorSnapshotConversationAndMessage(t *testing.T) {
	cases := []struct {
		method string
		local  string
		remote string
	}{
		{http.MethodGet, "/visitor/companies/company-1/snapshot", "/v1/visitor/companies/company-1/snapshot"},
		{http.MethodGet, "/visitor/companies/company-1/conversations/conv-1", "/v1/visitor/companies/company-1/conversations/conv-1"},
		{http.MethodPost, "/visitor/companies/company-1/conversations/conv-1/targets/agent-1/messages", "/v1/visitor/companies/company-1/conversations/conv-1/targets/agent-1/messages"},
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
