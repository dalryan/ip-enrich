# IP-Enrich

[![CI](https://github.com/dalryan/ip-enrich/actions/workflows/build.yml/badge.svg)](https://github.com/dalryan/ip-enrich/actions)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Version](https://img.shields.io/github/go-mod/go-version/dalryan/ip-enrich)](https://github.com/dalryan/ip-enrich/blob/main/go.mod)

IP-Enrich is a command-line tool for looking up IP addresses across five public threat intelligence providers. It queries providers in parallel and returns one JSON report with a result for each provider. No API keys are required.

![IP-Enrich listing providers and looking up an IP address](assets/demo.gif)

## Install

Download the [latest release](https://github.com/dalryan/ip-enrich/releases/latest) for your platform, extract the archive and place the binary on your `PATH`.

You can also install the latest release with Go.

```sh
go install github.com/dalryan/ip-enrich@latest
```

Check the installed version with `ip-enrich --version`. Release binaries also show the commit and build date.

## Usage

Look up one IPv4 or IPv6 address using all providers.

```sh
ip-enrich 1.1.1.1
```

Limit the lookup to Shodan and GreyNoise and allow up to 30 seconds for the entire scan.

```sh
ip-enrich 1.1.1.1 --providers shodan,greynoise --timeout 30
```

| Option | Description | Default |
| --- | --- | --- |
| `-p`, `--providers` | Comma-separated provider IDs | All providers |
| `-t`, `--timeout` | Shared deadline in seconds, as a positive integer | `10` |
| `-o`, `--output` | Indented JSON (`pretty`) or compact JSON (`json`) | `pretty` |

**Privacy** — Each selected provider receives the IP address you enter. IP-Enrich rejects private IPv4, unique-local IPv6 and shared CGNAT addresses (`100.64.0.0/10`) before sending any requests. The same checks apply to IPv4-mapped IPv6 addresses.

## Providers

Run `ip-enrich list` to see the available providers. Results follow this order regardless of which request finishes first.

| ID | Provider | Example data |
| --- | --- | --- |
| `greynoise` | GreyNoise | Classification and last observation |
| `ipapi` | IP API (ipapi.is) | Organization, ASN and location |
| `ipwhois` | IP Whois (ipwho.is) | ISP, ASN and time zone |
| `shodan` | Shodan InternetDB | Ports, hostnames and reported vulnerabilities |
| `stopforumspam` | Stop Forum Spam | Report frequency and last observation |

Repeated IDs trigger one lookup per provider. Unknown IDs produce a warning. An empty selection (`--providers=`) or a selection with no known IDs exits with code 2.

Respect each provider’s terms of service and rate limits.

## Working with JSON

The report contains the requested `ip`, a UTC `timestamp` and a `results` array. Use each result’s `outcome` to decide how to handle it. A provider can reject a lookup even when the HTTP status is 200.

| Outcome | Meaning |
| --- | --- |
| `success` | The provider returned a match. Its parsed fields are in `data`. |
| `not_found` | The lookup completed without a match. |
| `error` | The lookup failed. The `error` field explains why. |

Only successful results include `data`. The `status_code` field records the HTTP status, or 0 if no response arrived.

Save a report and use [jq](https://jqlang.org/) to inspect the outcome and HTTP status for each provider.

```sh
ip-enrich 1.1.1.1 -p greynoise,ipwhois,shodan -o json > report.json
jq -r '.results[] | [.provider_id, .outcome, .status_code] | @tsv' report.json
```

This example from an offline test shows all three outcomes.

```text
greynoise   not_found   404
ipwhois     error       200
shodan      success     200
```

Extract successful results from the same report while keeping their provider IDs.

```sh
jq '.results[] | select(.outcome == "success") | {provider_id, data}' report.json
```

### Rate limits

HTTP 429 results have an `outcome` of `error`. If the provider sends a valid `Retry-After` header, `retry_at` gives the suggested retry time in UTC (RFC 3339). IP-Enrich uses HTTP dates directly. For delays in seconds, it rounds the calculated time up to a whole second. It omits `retry_at` when the header is missing or invalid and never retries automatically.

List rate-limited providers and their retry times, with `null` for unknown times.

```sh
jq '.results[] | select(.status_code == 429) | {provider_id, retry_at}' report.json
```

## Exit codes

IP-Enrich writes reports to stdout and diagnostics to stderr. A scan can produce a report even if every lookup fails or the scan is interrupted.

| Code | Meaning |
| --- | --- |
| `0` | At least one lookup returned `success` or `not_found`, or a command such as `list` succeeded. |
| `1` | All lookups failed or a runtime error occurred, such as a failure to write the report. |
| `2` | Invalid arguments or options. |
| `130` | Ctrl+C or SIGTERM interrupted a running scan. |

If your script requires every lookup to complete, check each `outcome` even when the exit code is 0. In Bash, use `set -o pipefail` to detect a failed scan when piping output to another command.

## Build from source

Use the Go version specified in [go.mod](go.mod) or newer.

```sh
git clone https://github.com/dalryan/ip-enrich.git
cd ip-enrich
go build -o ip-enrich .
./ip-enrich --version
```

Local builds report `dev`. See [Testing](TESTING.md) for offline tests and release checks.

## Roadmap

- Support API keys for authenticated lookups.
- Show which providers support IPv6 and authentication.
- Offer a concise summary alongside the full report.
- Look up multiple IP addresses in one run.
