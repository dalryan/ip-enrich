package output_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/dalryan/ip-enrich/internal/output"
	"github.com/dalryan/ip-enrich/internal/provider"
	"github.com/dalryan/ip-enrich/internal/providers"
	"github.com/google/go-cmp/cmp"
)

func TestJSONFormatter_Format(t *testing.T) {
	const ip = "192.0.2.4"
	source := providers.NewShodan()
	limited := provider.NewErrorResult(source, http.StatusTooManyRequests)
	limited.RetryAt = time.Date(2026, 1, 1, 0, 2, 0, 0, time.UTC)
	report := output.NewReport(ip, "2026-01-01T00:00:00Z", []*provider.Result{
		provider.NewSuccessResult(source, http.StatusOK, map[string]string{"ip": ip}),
		provider.NewNotFoundResult(source, http.StatusNotFound),
		provider.NewErrorResult(source, http.StatusOK),
		provider.NewErrorResult(source, 0),
		limited,
	})
	const wantJSON = `{
		"ip": "192.0.2.4",
		"timestamp": "2026-01-01T00:00:00Z",
		"results": [
			{"provider_id":"shodan","provider_name":"Shodan","status_code":200,"outcome":"success","data":{"ip":"192.0.2.4"}},
			{"provider_id":"shodan","provider_name":"Shodan","status_code":404,"outcome":"not_found"},
			{"provider_id":"shodan","provider_name":"Shodan","status_code":200,"outcome":"error","error":"provider rejected lookup"},
			{"provider_id":"shodan","provider_name":"Shodan","status_code":0,"outcome":"error","error":"request failed"},
			{"provider_id":"shodan","provider_name":"Shodan","status_code":429,"outcome":"error","error":"rate limit exceeded (HTTP 429)","retry_at":"2026-01-01T00:02:00Z"}
		]
	}`
	var want any
	if err := json.Unmarshal([]byte(wantJSON), &want); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		pretty bool
	}{
		{name: "compact"},
		{name: "pretty", pretty: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := output.NewJSONFormatter(&buf, tt.pretty).Format(report); err != nil {
				t.Fatal(err)
			}
			var got any
			if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("report JSON mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
