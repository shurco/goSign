# Testing Guide

## Overview

This document describes the testing strategy and guidelines for the Firmisto project.

## Test Structure

### Test Types

1. **Unit Tests** - Test individual functions and methods in isolation (no external services)
2. **Database Tests** - Handler and service tests running against an isolated PostgreSQL clone per test (via [pgtestdb](https://github.com/peterldowns/pgtestdb))
3. **Benchmark Tests** - Measure performance of critical operations
4. **Frontend Tests** - Vitest unit tests in `web/private`

## Running Tests

### Backend (Go)

```bash
# Everything (DB and Redis tests are skipped automatically if the test services are down)
go test ./...

# With the race detector, as CI runs it (scripts/test-race says which packages it does not check)
./scripts/test-race ./...

# Single package
go test ./internal/handlers/api/ -v

# Benchmarks
go test ./internal/handlers/public/ -bench=. -benchmem
```

### Test Database

Database-backed tests connect to a dedicated PostgreSQL at `localhost:5453` (user `postgres`, password `password`, see `internal/testutil/db.go`). When it is not reachable, those tests are **skipped** with a `skip: pgtestdb unavailable` message — unit tests still run.

Start it together with the test Redis (below):

```bash
docker compose -f compose.dev.yaml up -d --wait pgtestdb testredis
```

Stop both when you no longer need them. This removes the two containers and their test data and leaves the other services alone:

```bash
docker compose -f compose.dev.yaml rm -sfv pgtestdb testredis
```

Both services have the `test` profile, so `docker compose -f compose.dev.yaml up` does not start them.

Each test gets its own database clone with:
- all migrations from `migrations/` applied
- fixtures from `fixtures/migration/` applied (separate goose history table)

No manual migration step is needed for tests.

### Test Redis

Most tests use an in-memory stub (`testutil.UseRedis`). The ones that depend on Redis itself, such as the request limits, call `testutil.NewTestRedis` and connect to `127.0.0.1:6390` with the password `stand`. Without it they are **skipped** locally and **fail** when `CI=true`. The command in "Test Database" starts it.

### Frontend (Svelte)

```bash
cd web/private
bun run test    # vitest run
bun run check   # svelte-check
bun run lint    # prettier + eslint
```

## Test Data

Fixtures live in `fixtures/migration/` and are applied automatically in Go tests. For the dev server, load them with:

```bash
./scripts/migration dev up
```

Test users (from fixtures):

```
Admin:  admin@firmisto.local / admin123 (role 3)
User 1: user1@firmisto.local / user123  (role 1)
User 2: user2@firmisto.local / user234  (role 1)
```

## Writing Tests

### Test Structure

```go
// Test Story: Feature Description
// As a [user type], I want to [action]
// so that [benefit]

func TestFeatureName(t *testing.T) {
    t.Run("scenario description", func(t *testing.T) {
        // Given: Setup test conditions
        // When: Perform action
        // Then: Assert expected results
    })
}
```

### Database Test Example

```go
func TestSomethingWithDB(t *testing.T) {
    pool := testutil.NewTestDB(t) // isolated clone, auto-skip without test DB
    db := queries.New(pool)
    // ...
}
```

### Best Practices

1. **Use table-driven tests** for multiple scenarios
2. **Test both happy and error paths**
3. **Use meaningful test names** describing the scenario
4. **Keep tests independent** (no shared state; pgtestdb gives each test its own DB)
5. **Clean up resources** in defer or t.Cleanup()
6. **Use testify/assert** for better error messages

## Security Testing

Covered security features:

- **Password Security** - bcrypt hashing, salt uniqueness, weak password rejection
- **Email Enumeration Prevention** - consistent responses for forgot password
- **Token Security** - validation, expiration handling, invalid token rejection, rotation

## Continuous Integration

GitHub Actions workflows:

- **test.yml** - golangci-lint + `./scripts/test-race ./...` with the tests of `third_party/go-pkcs12` (with the test database on 5453 and the test Redis on 6390), frontend `check`/`lint`/`test`, and `fuzz.yml` for 60 seconds
- **analyze.yml** - CodeQL static analysis
- **release.yml** - goreleaser builds on tags

## Troubleshooting

**Database tests are skipped**
- Start the test DB: see "Test Database" above (`localhost:5453`)

**Tests timeout**
- Increase timeout: `go test -timeout 60s`
- Check the test database is healthy: `docker logs firmisto-test-db`

**Import errors**
- Run: `go mod tidy`
- Check Go version against `go.mod`

## Additional Resources

- [Go Testing Best Practices](https://go.dev/doc/tutorial/add-a-test)
- [Testify Documentation](https://github.com/stretchr/testify)
- [pgtestdb](https://github.com/peterldowns/pgtestdb)
