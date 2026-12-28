package providers

import (
	"net/http"
	"testing"

	"github.com/dalryan/ip-enrich/internal/provider"
)

func TestStopForumSpam_EquivalentIPv6(t *testing.T) {
	body := []byte(`{"success":1,"ip":{"value":"2001:0db8:0:0:0:0:0:1","appears":0}}`)
	got, err := NewStopForumSpam().ParseResponse("2001:db8::1", body, http.StatusOK)
	if err != nil {
		t.Fatal(err)
	}
	if got.Outcome != provider.OutcomeSuccess {
		t.Errorf("Outcome = %q, want %q", got.Outcome, provider.OutcomeSuccess)
	}
}
