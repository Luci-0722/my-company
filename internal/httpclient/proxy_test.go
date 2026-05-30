package httpclient

import (
	"net/http"
	"net/url"
	"testing"

	"nocode_go/internal/domain"
)

func TestProxyFuncUsesAppProxySettings(t *testing.T) {
	proxy := proxyFunc(domain.ProxySettings{
		HTTP:    "http://127.0.0.1:7890",
		HTTPS:   "http://127.0.0.1:7891",
		NoProxy: []string{"localhost", ".internal.test"},
	})

	httpsURL, _ := url.Parse("https://api.deepseek.com/v1/models")
	got, err := proxy(&http.Request{URL: httpsURL})
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "http://127.0.0.1:7891" {
		t.Fatalf("https proxy = %s", got)
	}

	localURL, _ := url.Parse("https://svc.internal.test/v1/models")
	got, err = proxy(&http.Request{URL: localURL})
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("no_proxy should skip proxy, got %s", got)
	}
}

func TestProxyFuncReusesConfiguredProxyAcrossSchemes(t *testing.T) {
	proxy := proxyFunc(domain.ProxySettings{HTTPS: "http://127.0.0.1:7891"})

	httpURL, _ := url.Parse("http://api.deepseek.com/v1/models")
	got, err := proxy(&http.Request{URL: httpURL})
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "http://127.0.0.1:7891" {
		t.Fatalf("http proxy = %s", got)
	}

	proxy = proxyFunc(domain.ProxySettings{HTTP: "http://127.0.0.1:7890"})
	httpsURL, _ := url.Parse("https://api.deepseek.com/v1/models")
	got, err = proxy(&http.Request{URL: httpsURL})
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "http://127.0.0.1:7890" {
		t.Fatalf("https proxy = %s", got)
	}
}
