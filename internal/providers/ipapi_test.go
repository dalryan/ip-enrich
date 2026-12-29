package providers

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestIPAPI_ParseResponse(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    any
	}{
		{
			name:    "anonymous_response",
			fixture: "ipapi/anonymous.json",
			want: &IPAPIAnonymousResponse{
				IP:       "192.0.2.4",
				Hostname: ptr("gateway.example.org"),
				IsBogon:  ptr(false),
				Company:  ptr("Example Networks"),
				ASN:      ptr("AS64500 Example Networks"),
				City:     ptr("Oslo"),
				Region:   ptr("Oslo"),
				Country:  ptr("Norway"),
				Lat:      ptr(59.91),
				Lon:      ptr(10.75),
				Timezone: ptr("Europe/Oslo"),
				Docs:     "https://ipapi.is/free-tier.html?ref=api",
			},
		},
		{
			name:    "full_response",
			fixture: "ipapi/full.json",
			want: &IPAPIResponse{
				IP:           "192.0.2.4",
				RIR:          "RIPE",
				IsVPN:        ptr(false),
				IsDatacenter: ptr(true),
				Company: &IPAPICompany{
					Name:   "Example Networks",
					Domain: "example.org",
					Type:   "isp",
				},
				ASN: &IPAPIASN{
					ASN:   64500,
					Org:   "Example Networks",
					Route: "192.0.2.0/24",
				},
				Location: &IPAPILocation{
					City:       "Oslo",
					Latitude:   59.91,
					Longitude:  10.75,
					IsEUMember: ptr(false),
				},
				Elapsed: ptr(0.25),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := loadFixture(t, tt.fixture)
			got, err := NewIPAPI().ParseResponse("192.0.2.4", body, http.StatusOK)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil {
				t.Fatal("ParseResponse() returned a nil result")
			}
			if got.Error != "" {
				t.Fatal(got.Error)
			}
			if diff := cmp.Diff(tt.want, got.Data); diff != "" {
				t.Errorf("ParseResponse() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestIPAPIResponse_JSON(t *testing.T) {
	response := IPAPIResponse{IP: "192.0.2.4", IsVPN: ptr(false)}
	data, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"ip": "192.0.2.4", "is_vpn": false, "company": nil, "asn": nil}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("JSON mismatch (-want +got):\n%s", diff)
	}
}
