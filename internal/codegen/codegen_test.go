package codegen

import (
	"strings"
	"testing"

	"github.com/d0mkaaa/gopull/internal/store"
)

func sampleRequest() store.Request {
	return store.Request{
		Method: "post",
		URL:    "https://api.example.com/users/:id",
		Path:   []store.Param{{Key: "id", Value: "42", Enabled: true}},
		Query:  []store.Param{{Key: "verbose", Value: "true", Enabled: true}},
		Headers: []store.Header{
			{Key: "Content-Type", Value: "application/json", Enabled: true},
			{Key: "X-Disabled", Value: "no", Enabled: false},
		},
		Body: store.Body{Mode: "raw", Raw: `{"name":"ada"}`},
		Auth: store.Auth{Type: "bearer", Token: "sekret"},
	}
}

func TestEffectiveURLAppliesPathAndQuery(t *testing.T) {
	got := effectiveURL(sampleRequest())
	if !strings.Contains(got, "/users/42") {
		t.Errorf("path param not applied: %s", got)
	}
	if !strings.Contains(got, "verbose=true") {
		t.Errorf("query param not applied: %s", got)
	}
	if strings.Contains(got, ":id") {
		t.Errorf("placeholder left in URL: %s", got)
	}
}

func TestEffectiveURLMatchesWholePathParamNames(t *testing.T) {
	req := store.Request{
		URL: "https://api.example.com/users/:idType/:id",
		Path: []store.Param{
			{Key: "id", Value: "7", Enabled: true},
			{Key: "idType", Value: "staff", Enabled: true},
		},
	}
	if got := effectiveURL(req); got != "https://api.example.com/users/staff/7" {
		t.Fatalf("url: got %q", got)
	}
}

func TestEffectiveURLMatchesTheURLTheAppSends(t *testing.T) {
	req := store.Request{
		URL:  "https://api.example.com/files/:name",
		Path: []store.Param{{Key: "name", Value: "a b", Enabled: true}},
	}
	if got := effectiveURL(req); got != "https://api.example.com/files/a%20b" {
		t.Fatalf("url: got %q", got)
	}
}

func TestCurlIncludesMethodAuthBody(t *testing.T) {
	out := Curl(sampleRequest())
	// curl tokens are joined with " \\\n  ", so a flag and its value land on
	// separate lines; assert the pieces independently.
	for _, want := range []string{"-X", "POST", "Authorization: Bearer sekret", "--data-raw", "/users/42"} {
		if !strings.Contains(out, want) {
			t.Errorf("curl missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "X-Disabled") {
		t.Errorf("disabled header should be omitted:\n%s", out)
	}
}

func TestHTTPieUsesNativeAuthAndRaw(t *testing.T) {
	out := HTTPie(sampleRequest())
	for _, want := range []string{"http", "-A bearer", "-a 'sekret'", "POST", "--raw="} {
		if !strings.Contains(out, want) {
			t.Errorf("httpie missing %q:\n%s", want, out)
		}
	}
}

func TestJavaScriptFetchShape(t *testing.T) {
	out := JavaScript(sampleRequest())
	for _, want := range []string{"fetch(", `method: "POST"`, "headers: {", `"Authorization": "Bearer sekret"`, "body:"} {
		if !strings.Contains(out, want) {
			t.Errorf("javascript missing %q:\n%s", want, out)
		}
	}
}

func TestPythonRequestsShape(t *testing.T) {
	out := Python(sampleRequest())
	for _, want := range []string{"import requests", "requests.request(", `"POST"`, "headers={", "data="} {
		if !strings.Contains(out, want) {
			t.Errorf("python missing %q:\n%s", want, out)
		}
	}
}

func TestGoNetHTTPShape(t *testing.T) {
	out := GoNetHTTP(sampleRequest())
	for _, want := range []string{"http.NewRequest(", `"POST"`, "req.Header.Set(", "strings.NewReader(", "DefaultClient.Do"} {
		if !strings.Contains(out, want) {
			t.Errorf("go missing %q:\n%s", want, out)
		}
	}
}

func TestBasicAuthEncoding(t *testing.T) {
	req := store.Request{Method: "GET", URL: "https://x.test", Auth: store.Auth{Type: "basic", User: "u", Pass: "p"}}
	// u:p -> dTpw in base64
	if out := GoNetHTTP(req); !strings.Contains(out, "Basic dTpw") {
		t.Errorf("basic auth not base64-encoded:\n%s", out)
	}
	out := Curl(req)
	if !strings.Contains(out, "-u") || !strings.Contains(out, "'u:p'") {
		t.Errorf("curl should use -u for basic auth:\n%s", out)
	}
}

func TestTargetsCoverAllGenerators(t *testing.T) {
	req := sampleRequest()
	for _, target := range Targets() {
		if target.Gen == nil {
			t.Fatalf("target %q has nil Gen", target.ID)
		}
		if out := target.Gen(req); strings.TrimSpace(out) == "" {
			t.Fatalf("target %q produced empty output", target.ID)
		}
	}
}

func TestGetDefaultsToGETForEmptyMethod(t *testing.T) {
	req := store.Request{URL: "https://x.test"}
	if out := Curl(req); strings.Contains(out, "-X") {
		t.Errorf("empty/GET method should not emit -X:\n%s", out)
	}
}
