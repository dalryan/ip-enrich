# Testing IP-Enrich

Run these commands from the directory containing `go.mod`. The default suite runs offline and requires no provider credentials.

```sh
go mod tidy -diff
go mod verify
go test ./...
go vet ./...
go test -race -shuffle=on -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

CI checks Go modules on Linux. `go mod tidy -diff` reports required changes to `go.mod` and `go.sum` without editing them. `go mod verify` checks downloaded dependencies for local modifications.

CI runs vet and the race-enabled suite on Linux and macOS. The race detector requires cgo and a C compiler. Use the coverage report to find untested paths. There is no percentage threshold.

To rerun one case, pass its test and subtest names separated by a slash.

```sh
go test ./internal/providers -run '^TestIPAPI_ParseResponse$/^anonymous_response$' -count=1 -v
```

For intermittent failures, try `go test -count=20 -shuffle=on ./...`. Replay a reported shuffle seed with `-shuffle=<seed>`. Use channels or `testing/synctest` to coordinate concurrent work. Avoid sleeps that assume how quickly another goroutine will run.

## Checking release metadata

Linux CI builds a snapshot using the release configuration and checks the version, commit and build date printed by the binary. To reproduce the build locally, use the GoReleaser version pinned in [the build workflow](.github/workflows/build.yml).

```sh
goreleaser build --snapshot --single-target --output dist/ip-enrich
./dist/ip-enrich --version
```

The version should have one leading `v` followed by the snapshot version in `dist/metadata.json`. The commit should match `git rev-parse HEAD` and the build date should match the metadata timestamp in UTC to the second.

## Where a test belongs

| Behavior | File | Approach |
| --- | --- | --- |
| Request URL, method, headers and response parsing | `internal/providers/<id>_test.go` | Call the provider directly with a fixture or inline input. |
| HTTP failures, cancellation and collected results | `internal/provider/executor_test.go` | Inject an HTTP client with `provider.WithHTTPClient`. Use a fake transport or a local `httptest` server. |
| Registry sorting, duplicate IDs and filtering | `internal/provider/registry_test.go` | Create a fresh registry per case. |
| Report keys, values and omitted fields | `internal/output/json_test.go` | Format into a buffer. Decode with independent JSON keys so changes to production tags are visible. |
| Arguments, flags and diagnostics | `cmd/root_test.go`, `cmd/list_test.go` | Create a fresh command, set arguments and capture stdout and stderr separately. Check invalid inputs send zero requests. |
| Process exit codes and signals | `main_test.go` | Run an isolated child with an offline transport and a bounded timeout. |

## Choosing cases

Each case should protect a behavior we rely on, a known regression or a documented provider contract. Start with the smallest example that would catch the bug. Add another case when it exercises a different decision in our code.

For example, Shodan and GreyNoise treat HTTP 404 as a completed lookup with no match. Other providers can report an error for the same status. Test that distinction. One malformed response in the executor suite covers how a parser failure reaches the report. Repeating JSON decoder failures for every provider adds little value.

## Writing a test

- Add a regression case for each bug. Check that it fails for the intended reason before applying the fix when possible.
- Keep tests beside the source. Use `TestType_Method` or `TestFunction`, with descriptive subtests such as `missing_ip` or `rate_limited`.
- Use a plain test for a single scenario. When cases share the same steps, use a table named `tests`, named fields, `tt` and `t.Run`. Prefer named HTTP constants.
- Use the standard library for setup and simple checks. Use [go-cmp](https://pkg.go.dev/github.com/google/go-cmp/cmp) for nested structs, slices and maps. Keep the dependency in test files.
- Compare stable values with `cmp.Diff(want, got)`. When a diagnostic can vary, check its presence separately. For JSON contracts, compare decoded values so whitespace and object key order are irrelevant. Preserve differences between omitted fields, nulls, false and zero where they affect callers.
- Report the field, actual value and expected value in that order. Use `t.Fatalf` when a prerequisite fails and `t.Errorf` for independent checks.
- Mark helpers with `t.Helper()`. Put helpers shared within a package in `helpers_test.go`. Keep one-off helpers close to their tests.
- Use `t.Context()` and `t.Cleanup()` for test-scoped work. Use `t.Parallel()` only when cases have independent state. Keep changes to process-wide handlers, arguments and HTTP defaults isolated.

### Example comparison

An expected response struct makes the provider contract visible. The diff reports all changed fields together.

```go
func TestShodan_ParseResponse(t *testing.T) {
	body := []byte(`{"ip":"192.0.2.4","ports":[443]}`)
	got, err := NewShodan().ParseResponse("192.0.2.4", body, http.StatusOK)
	if err != nil {
		t.Fatal(err)
	}
	want := ShodanResponse{IP: "192.0.2.4", Ports: []int{443}}
	if diff := cmp.Diff(want, got.Data); diff != "" {
		t.Errorf("ParseResponse() mismatch (-want +got):\n%s", diff)
	}
}
```

## Provider fixtures

Store representative, sanitized JSON in `internal/providers/testdata/<id>/`. Use `loadFixture(t, "ipapi/anonymous.json")` from provider tests. Keep tiny inputs such as malformed JSON inline. Remove credentials and identifying data. Record the source and date alongside a fixture when an upstream schema changes.

Use separate fixtures for genuinely different response shapes, such as the anonymous and full ipapi.is responses. Check provider-specific decisions such as a rejection carried in HTTP 200. Exercise shared behavior, including transport errors, in the executor suite. Keep live lookups opt-in and outside the default suite.
