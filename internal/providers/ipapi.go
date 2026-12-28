package providers

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/dalryan/ip-enrich/internal/provider"
)

// IPAPIAnonymousResponse models the flat keyless response. Unknown values are null.
type IPAPIAnonymousResponse struct {
	IP       string   `json:"ip"`
	Hostname *string  `json:"hostname"`
	IsBogon  *bool    `json:"is_bogon"`
	Company  *string  `json:"company"`
	ASN      *string  `json:"asn"`
	City     *string  `json:"city"`
	Region   *string  `json:"region"`
	Country  *string  `json:"country"`
	Lat      *float64 `json:"lat"`
	Lon      *float64 `json:"lon"`
	Timezone *string  `json:"timezone"`
	Docs     string   `json:"docs"`
}

// IPAPIResponse models the full response. Missing detection flags stay distinct from false.
type IPAPIResponse struct {
	IP           string         `json:"ip"`
	Hostname     string         `json:"hostname,omitempty"`
	RIR          string         `json:"rir,omitempty"`
	IsBogon      *bool          `json:"is_bogon,omitempty"`
	IsDatacenter *bool          `json:"is_datacenter,omitempty"`
	IsTor        *bool          `json:"is_tor,omitempty"`
	IsProxy      *bool          `json:"is_proxy,omitempty"`
	IsVPN        *bool          `json:"is_vpn,omitempty"`
	IsAbuser     *bool          `json:"is_abuser,omitempty"`
	Company      *IPAPICompany  `json:"company"`
	ASN          *IPAPIASN      `json:"asn"`
	Location     *IPAPILocation `json:"location,omitempty"`
	Elapsed      *float64       `json:"elapsed_ms,omitempty"`
}

// IPAPICompany describes the organization that owns the address.
type IPAPICompany struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
	Type   string `json:"type"`
}

// IPAPIASN describes the autonomous system announcing the address.
type IPAPIASN struct {
	ASN    int    `json:"asn"`
	Org    string `json:"org"`
	Route  string `json:"route"`
	Domain string `json:"domain,omitempty"`
	Type   string `json:"type,omitempty"`
}

// IPAPILocation contains the nested location in a full response.
type IPAPILocation struct {
	Continent     string  `json:"continent"`
	Country       string  `json:"country"`
	CountryCode   string  `json:"country_code"`
	State         string  `json:"state"`
	City          string  `json:"city"`
	Latitude      float64 `json:"latitude"`
	Longitude     float64 `json:"longitude"`
	Zip           string  `json:"zip"`
	Timezone      string  `json:"timezone"`
	LocalTime     string  `json:"local_time"`
	LocalTimeUnix int64   `json:"local_time_unix"`
	IsInEU        *bool   `json:"is_in_european_union,omitempty"`
	IsEUMember    *bool   `json:"is_eu_member,omitempty"`
}

// IPAPI implements the Provider interface for ipapi.is.
type IPAPI struct {
	provider.BaseProvider
}

// NewIPAPI creates a new IPAPI provider.
func NewIPAPI() *IPAPI {
	return &IPAPI{
		BaseProvider: provider.BaseProvider{
			ProviderName: "IP API",
			ProviderID:   "ipapi",
			URLTemplate:  "https://api.ipapi.is/?q={ip}",
		},
	}
}

// ParseResponse parses the ipapi.is API response into normalized fields.
func (i *IPAPI) ParseResponse(ip string, body []byte, statusCode int) (*provider.Result, error) {
	if statusCode != http.StatusOK {
		return provider.NewErrorResult(i, statusCode, fmt.Errorf("unexpected status code: %d", statusCode)), nil
	}

	var metadata struct {
		IP   string `json:"ip"`
		Docs string `json:"docs"`
	}
	if err := json.Unmarshal(body, &metadata); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	if err := validateResponseIP(ip, metadata.IP); err != nil {
		return nil, err
	}

	// ipapi.is explicitly documents the "docs" field as the marker for anonymous
	// responses. See "Without a key" at https://ipapi.is/developers.html
	var resp any
	if metadata.Docs != "" {
		resp = &IPAPIAnonymousResponse{}
	} else {
		resp = &IPAPIResponse{}
	}
	if err := json.Unmarshal(body, resp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return provider.NewSuccessResult(i, statusCode, resp), nil
}

func init() {
	provider.Register(NewIPAPI())
}
