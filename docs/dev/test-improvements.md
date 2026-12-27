# Regression tests

Use the smallest test that reproduces the failure. Run these examples from the repository root.

## Cache and execution

```sh
go test -count=1 ./src/executor -run 'Test(Cache|TargetedCache|SharedCache|ParallelCache|NoCache|Bypass)'
go test -count=1 ./src/cli -run TestDryRunMatchesTargetedBuild
```

Change one input at a time. Check which commands ran and which packages used the cache. Include an unrelated package so the test catches unnecessary rebuilds. For `--no-cache`, check that the next normal run can still use its previous entry.

See [dependency and input changes](../../src/executor/cache_invalidation_test.go) and [cache policy](../../src/executor/phase_cache_test.go).

## MCP tools and resources

```sh
go test -count=1 ./src/mcp
go test -count=1 ./tests/integration/mcp -run TestE2E
```

Check what a client can list and call. For each restricted capability, try a direct request from a profile without access. Change a resource file between reads and confirm the second read returns the new contents.

See [profile tests](../../src/mcp/profiles_test.go) and [resource tests](../../src/mcp/resources_test.go).

## Provider errors

```sh
go test -count=1 ./src/agent
```

Use a local HTTP server or a scripted response. Cover the status code, response parsing and error message without sending a request to a provider.
