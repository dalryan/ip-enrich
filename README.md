# IP-Enrich

[![CI](https://github.com/dalryan/ip-enrich/actions/workflows/build.yml/badge.svg)](https://github.com/dalryan/ip-enrich/actions)
[![Go Report Card](https://goreportcard.com/badge/github.com/dalryan/ip-enrich)](https://goreportcard.com/report/github.com/dalryan/ip-enrich)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/github/go-mod/go-version/dalryan/ip-enrich)](https://github.com/dalryan/ip-enrich/blob/main/go.mod)

**A very fast threat intel aggregator.**

IP-Enrich takes a single IP target and concurrently fetches real-time intel from public sources.

## Install

### Binary (Recommended)
Download a pre-compiled binary for your OS from the [Releases Page](https://github.com/dalryan/ip-enrich/releases).

### Go install (Also Recommended)
```shell
go install github.com/dalryan/ip-enrich@v0.1.0
```

### Build from source
```shell
git clone https://github.com/dalryan/ip-enrich.git
cd ip-enrich
go build -o ip-enrich .
```

See [Testing](TESTING.md) for local checks, fixture conventions and guidance on choosing test cases.

Run `ip-enrich --version` to check the installed version. Release binaries also show the commit and build date. Local builds report `dev`.

## Usage

![Demo](assets/demo.gif)

### Basic scan

Scan an IP using all providers

```shell
ip-enrich 8.8.8.8
```

For private IPv4 addresses, unique-local IPv6 addresses and shared CGNAT addresses (`100.64.0.0/10`), the CLI exits with code 2 before sending any provider requests. This also applies to IPv4-mapped IPv6 addresses in those ranges.

### List all providers
```shell
ip-enrich list
```

### Advanced Filtering

Scan an IP using only specific providers (comma-separated):

```shell
ip-enrich 1.1.1.1 --providers shodan,greynoise
```

Omit `--providers` to query all providers. An empty value (`--providers=`) exits with code 2 before any requests are sent.

Lookups run concurrently. Reports show the selected providers in the same order as `ip-enrich list`, regardless of which lookup finishes first.

### Scan timeout

All provider requests share a 10-second deadline by default. Use `--timeout` (`-t`) to set a positive number of seconds for the scan.

```shell
ip-enrich 1.1.1.1 --timeout 30
```

### Automation & Piping

Filter by `outcome` to select providers that returned data. A lookup can fail even when the HTTP status is 200.

| Outcome | Meaning |
| --- | --- |
| `success` | `data` contains selected fields parsed from the provider response. |
| `not_found` | The lookup completed without a match, such as a Shodan or GreyNoise 404. |
| `error` | The lookup failed. See `error` for details. |

Only successful results include `data`. The `status_code` field records the HTTP status, or 0 if no response was received.

```shell
ip-enrich 1.1.1.1 --output json | jq '.results[] | select(.outcome == "success") | .data'
```

## Supported providers:
- shodan
- ipapi
- ipwhois
- stopforumspam
- greynoise


## Exit codes

The CLI writes scan reports to stdout and diagnostics to stderr. It still writes a JSON report when every provider fails or a running scan is interrupted.

| Code | Meaning |
| --- | --- |
| 0 | At least one lookup completed, including an expected no-match. Other providers may have failed. Successful commands such as `list` also return 0. |
| 1 | All lookups failed or the CLI encountered a runtime error, such as a report write failure. |
| 2 | Invalid arguments or options, including a provider selection with no known providers. |
| 130 | The running scan was interrupted by Ctrl+C or SIGTERM. |

When piping to another command in Bash, enable `set -o pipefail` to detect a failed scan.

## Roadmap

### Features
- [ ] Add support for domain translation
- [ ] Add support for API Keys / Tokens
- [ ] Add support for bulk enrichment
- [ ] Add support for local DB integration
- [ ] Add an optional "summary" 

### Providers
- [ ] BGPView API
- [ ] Team Cymru


## Disclaimer & Responsible Use

- Be responsible when using this tool.
- Always respect the rate-limits and ToS defined by the downstream services. Don't abuse them.
