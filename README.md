# go-repoflow

Go library and command-line client for the [RepoFlow](https://www.repoflow.io/) API.

> :warning: **Only the stable RepoFlow API is supported.**

- [Installation](#installation)
- [Configuration](#configuration)
- [CLI usage](#cli-usage)
- [Library usage](#library-usage)
- [Development](#development)

## Installation

### Binary

Download the archive for your OS and architecture (linux, darwin, windows / amd64, arm64)
from the [releases page](https://github.com/fe80/go-repoflow/releases). The binary in the
archive is named `go-repoflow`.

### From source

```sh
go install github.com/fe80/go-repoflow/cmd/repoflow@latest
```

This installs a binary named `repoflow`, used in the examples below.

## Configuration

The client reads its settings from environment variables and/or a configuration file.
Environment variables take precedence over the file.

| Setting | Environment variable | Description             | Example                 | Default                 |
|---------|----------------------|-------------------------|-------------------------|-------------------------|
| `url`   | `REPOFLOW_URL`       | RepoFlow API URL        | `https://repo.flow/api` | `https://127.0.0.1/api` |
| `token` | `REPOFLOW_TOKEN`     | RepoFlow personal token | `pat-xxx`               |                         |

The configuration file is named `config` (`config.yaml`, `config.json`, `config.toml`, ...)
and is looked up in `./configs/` then in the current directory:

```yaml
# configs/config.yaml
url: https://repo.flow/api
token: pat-xxx
```

## CLI usage

```
repoflow [command] [flags]
```

Global flags:

| Flag             | Description                                    |
|------------------|------------------------------------------------|
| `-o`, `--output` | Output format: `text` (default), `yaml`, `json` |
| `--debug`        | Enable debug logging                           |

Shell completion is available with `repoflow completion [bash|zsh|fish|powershell]`.

### Workspaces

```sh
repoflow workspace list
repoflow workspace get <workspace>
repoflow workspace create <name> [-p <package-limit>] [-b <bandwidth-limit>] [-s <storage-limit>] [-c <comments>]
repoflow workspace delete <workspace>
```

Limits are optional; bandwidth and storage limits are in bytes.

### Repositories

Every repository command needs the workspace: `-w`, `--workspace <workspace>` (ID or name).

```sh
repoflow repository list -w <workspace>
repoflow repository get <repository> -w <workspace>
repoflow repository delete <repository> -w <workspace>
repoflow repository prune <repository> -w <workspace>   # delete the repository content only
```

#### Create

`-t`, `--type` (package type, e.g. `npm`, `docker`, `pypi`) is required.

```sh
# Local repository
repoflow repository create local <name> -w <workspace> -t npm

# Remote repository (proxy of an upstream registry)
repoflow repository create remote <name> -w <workspace> -t npm \
  -r https://registry.npmjs.org [-u <username>] [-p <password>] \
  [-c] [--file-cache-ttr <ms>] [--metadata-cache-ttr <ms>]

# Virtual repository (aggregates other repositories)
repoflow repository create virtual <name> -w <workspace> -t npm \
  -r <child-id>,<child-id> [--local-repository <child-id>]
```

| Flag                       | Repository | Description                                                                     |
|----------------------------|------------|---------------------------------------------------------------------------------|
| `-r`, `--remote-url`       | remote     | URL of the upstream repository (required)                                       |
| `-u`, `--remote-username`  | remote     | Username of the upstream repository                                             |
| `-p`, `--remote-password`  | remote     | Password of the upstream repository                                             |
| `-c`, `--cache`            | remote     | Enable caching                                                                  |
| `--file-cache-ttr`         | remote     | Milliseconds before cached files are revalidated (`-1`: cached indefinitely)    |
| `--metadata-cache-ttr`     | remote     | Milliseconds before cached metadata is revalidated (`-1`: cached indefinitely)  |
| `-r`, `--child-repository` | virtual    | IDs of the repositories included (required)                                     |
| `--local-repository`       | virtual    | ID of the local repository receiving uploads (must also be a child repository) |

#### Update

Only the flags given are changed, other settings are left as they are.

```sh
repoflow repository update remote <repository> -w <workspace> \
  [--name <new-name>] [-r <url>] [-u <username>] [-p <password>] \
  [--cache | --cache=false] [--file-cache-ttr <ms>] [--metadata-cache-ttr <ms>]

repoflow repository update virtual <repository> -w <workspace> \
  [--name <new-name>] [-r <child-id>,<child-id>] [--local-repository <child-id>]
```

`-r` on a virtual repository replaces the whole list of child repositories.

#### Visibility

```sh
repoflow repository visibility <repository> public -w <workspace> [--permission canView|canDeploy|canManage]
repoflow repository visibility <repository> private -w <workspace>
```

`--permission` sets what anonymous users can do on a public repository (`canView` by default).

## Library usage

```go
package main

import (
	"fmt"
	"log"

	"github.com/fe80/go-repoflow/pkg/repoflow"
)

func main() {
	client := repoflow.NewClient("https://repo.flow/api", "pat-xxx")

	repo, err := client.CreateLocalRepository("my-workspace", repoflow.RepositoryOptions{
		Name:        "npm-local",
		PackageType: "npm",
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(repo.Id)
}
```

Every HTTP status >= 400 is returned as a `*repoflow.APIErrors`, with the status in
`StatusCode` and the details sent by RepoFlow in `Errors`. Use `repoflow.IsNotFound(err)`
to detect a missing object:

```go
repo, err := client.GetRepository("my-workspace", "npm-local")
if repoflow.IsNotFound(err) {
	// the repository does not exist
}
```

See the [package documentation](https://pkg.go.dev/github.com/fe80/go-repoflow/pkg/repoflow)
for every available call.

## Development

```sh
gofmt -l .
go vet ./...
go test -race ./...
```

[pre-commit](https://pre-commit.com/) hooks (`gofmt`, Conventional Commits) are configured
in `.pre-commit-config.yaml`:

```sh
pre-commit install --hook-type pre-commit --hook-type commit-msg
```
