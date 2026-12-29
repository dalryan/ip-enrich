package provider_test

import (
	"testing"

	"github.com/dalryan/ip-enrich/internal/provider"
	"github.com/dalryan/ip-enrich/internal/version"
)

func TestBaseProvider_UserAgent(t *testing.T) {
	source := provider.BaseProvider{URLTemplate: "https://example.invalid/{ip}"}
	req, err := source.BuildRequest(t.Context(), "192.0.2.4")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := req.UserAgent(), "ip-enrich/"+version.Version; got != want {
		t.Errorf("User-Agent = %q, want %q", got, want)
	}
}
