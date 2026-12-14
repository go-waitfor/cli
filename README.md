# waitfor CLI

Wait for files, processes, HTTP endpoints and databases before starting a command.
The CLI checks resources concurrently using [waitfor v2](https://github.com/go-waitfor/waitfor).
The command starts once, after every resource is ready.

```sh
waitfor -r 'postgres://user:password@localhost:5432/mydb' \
        -r http://localhost:8080/health \
        --interval 500ms --max-interval 10s npm start
```

The child’s stdout and stderr stream together to stdout as they arrive, without
an added newline. If the child exits with a nonzero status, the CLI preserves
that status. Configuration or readiness failures prevent execution and return
status 1.

## Installation

Download a binary from [GitHub Releases](https://github.com/go-waitfor/cli/releases)
or use the [install script](https://github.com/go-waitfor/cli/blob/main/install.sh)
on Linux or macOS. To install the latest tagged CLI with Go, run

```sh
go install github.com/go-waitfor/cli/waitfor@latest
```

To try this revision before release, use Go 1.26 or newer in the checkout.

```sh
make build
./bin/waitfor --help
```

## Usage

```text
waitfor [options] -r URL [-r URL ...] command [arguments...]
```

Place waitfor options before the executable. Subsequent arguments go to the
command unchanged. Repeat `-r` to require multiple resources, or set
`WAITFOR_RESOURCE` to a comma-separated list. Command-line flags override
their corresponding environment values.

| Option | Environment variable | Default | Meaning |
| --- | --- | --- | --- |
| `--resource`, `-r` | `WAITFOR_RESOURCE` | Required | Resource URL |
| `--attempts`, `-a` | `WAITFOR_ATTEMPTS` | `5` | Total attempts per resource, including the first. Zero allows unlimited attempts. |
| `--interval` | `WAITFOR_INTERVAL` | `5s` | Initial exponential backoff interval |
| `--max-interval` | `WAITFOR_MAX_INTERVAL` | `60s` | Maximum retry delay, including jitter |
| `--help`, `-h` | | | Show help |
| `--version`, `-v` | | | Show the version in versioned builds |

Both interval settings still accept whole seconds. For example, `3` and `3s`
are equivalent. They also accept Go durations such as `250ms` or `1m30s`.
Both must be positive, and the maximum must be at least the initial interval.
With `--attempts 0`, retryable failures have no elapsed time limit.

```sh
export WAITFOR_RESOURCE="http://localhost:8080/health,file://./config.json"
export WAITFOR_ATTEMPTS=10
export WAITFOR_INTERVAL=3
export WAITFOR_MAX_INTERVAL=30s
waitfor npm start
```

## Resource examples

| Resource | Supported schemes | Check |
| --- | --- | --- |
| HTTP | `http`, `https` | GET returns a 2xx or 3xx status |
| PostgreSQL | `postgres`, `postgresql` | Database ping |
| MySQL | `mysql` | Database ping over TCP |
| MongoDB | `mongodb`, `mongodb+srv` | Primary ping |
| Filesystem | `file` | File or directory exists |
| Process | `proc` | A running process matches the executable name |

Quote URLs containing shell metacharacters and percent-encode special characters
in usernames and passwords.

```sh
waitfor -r https://example.org/health ./start-app.sh
waitfor -r 'postgresql://user:password@localhost:5432/app?sslmode=require&connect_timeout=5' ./start-app.sh
waitfor -r 'mysql://user:password@localhost:3306/app?timeout=5s' ./start-app.sh
waitfor -r mongodb://localhost:27017/app ./start-app.sh
waitfor -r file:///path/to/file -r file://./config ./start-app.sh
waitfor -r proc://nginx ./start-app.sh
```

## Development

```sh
go mod tidy -diff
go vet ./...
go test ./...
go test -race ./...
make build
```

Tests use a local HTTP server and a helper subprocess. The CLI builds as a
standalone Go module without a Go workspace or local module replacements.
