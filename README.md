# go-fox

`go-fox` is a CLI app written in Go that archives files from a selected directory and uploads the resulting ZIP archive to Google Drive.

## Status

The application is fully wired and ready to build: the CLI commands, YAML configuration, logger, filesystem walker, concurrent ZIP archiver, Google Drive API client, and core workflow are connected.

To upload to Google Drive, you must provide your own Google Cloud OAuth desktop credentials and complete the OAuth authorization on the first run. Without valid credentials, `go-fox run` exits with an error before archiving and uploading. After a successful upload, the generated archive remains in `archive_dir`.

## Features

- Loads all paths and archive settings from a single YAML configuration file.
- Filters out files by excluded extensions, including compound extensions like `.tar.gz`.
- Creates ZIP archives concurrently with a configurable worker pool.
- Uploads archives to Google Drive using OAuth 2.0.
- Writes structured logs to a file and lets you inspect them from the CLI.
- Handles `SIGINT`/`SIGTERM` and cancels Google Drive requests when the context is canceled.

## Requirements

- [Go](https://go.dev/dl/) 1.27+
- A Google Cloud OAuth client credentials file with the Google Drive API enabled

## Build

```bash
git clone https://github.com/cyril-zenuk/go-fox.git
cd go-fox

go build -o go-fox .
./go-fox --help
```

To embed a release version:

```bash
go build \
  -ldflags "-X github.com/cyril-zenuk/go-fox/cmd.Version=v0.1.0" \
  -o go-fox .
./go-fox --version
```

Or run directly without building:

```bash
go run . --help
```

## Quick start

1. Download OAuth client credentials for a desktop application from Google Cloud Console and save them to `~/.go-fox/credentials.json` (or set `credentials_file` in the config to another path).
2. Create the default configuration:

```bash
go-fox settings init
```

This creates `~/.go-fox/config.yaml` and `~/.go-fox/extensions.json`.

3. Edit `~/.go-fox/config.yaml`. `source_dir` defaults to the working directory where `settings init` was run, so make sure it points to the folder you want to archive. You can inspect the effective paths with:

```bash
go-fox settings show
```

4. Optionally exclude file extensions:

```bash
go-fox settings extensions .json .exe .tar.gz
```

5. Run the application:

```bash
go-fox run
```

On the first run, `go-fox` prints an authorization URL, asks for the OAuth code, and saves the resulting token to `token_file` for future runs. If a run fails, inspect the log with `go-fox log`.

## Configuration

The default configuration path is `~/.go-fox/config.yaml`. Override it with `--config <path>` or the `GO_FOX_CONFIG` environment variable.

Example configuration:

```yaml
source_dir: /home/user/Documents
archive_dir: /home/user/.go-fox/archives
archive_name: go-fox-archive.zip
extensions_file: /home/user/.go-fox/extensions.json
log_file: /home/user/.go-fox/go-fox.log
credentials_file: /home/user/.go-fox/credentials.json
token_file: /home/user/.go-fox/token.json
max_workers: 4
```

| Field              | Default                                      | Description                                      |
|--------------------|----------------------------------------------|--------------------------------------------------|
| `source_dir`       | Current working directory when config is created | Directory to scan for files                   |
| `archive_dir`      | `~/.go-fox/archives`                         | Directory where the ZIP archive is created       |
| `archive_name`     | `go-fox-archive.zip`                         | Archive file name; must end with `.zip`          |
| `extensions_file`  | `~/.go-fox/extensions.json`                  | JSON file with excluded extensions               |
| `log_file`         | `~/.go-fox/go-fox.log`                       | Application log file                             |
| `credentials_file` | `~/.go-fox/credentials.json`                 | Google OAuth client credentials                  |
| `token_file`       | `~/.go-fox/token.json`                       | Saved OAuth token                                |
| `max_workers`      | `4`                                          | Number of concurrent archive workers             |

Configuration notes:

- `~` and environment variables such as `$HOME` are expanded in path fields.
- Relative paths are resolved relative to the directory containing the config file.
- Unknown YAML fields are rejected to catch typos.
- Missing runtime directories and an empty `extensions_file` are created automatically by `go-fox run`.

## Commands

| Command | Description |
|---------|-------------|
| `go-fox run` | Walk `source_dir`, create the ZIP archive, and upload it to Google Drive |
| `go-fox log` | Show the application log file (last 100 lines by default) |
| `go-fox log --lines 0` | Show the entire log file |
| `go-fox settings` | Show the effective configuration |
| `go-fox settings show` | Show the effective configuration |
| `go-fox settings init [--force]` | Create the default configuration file |
| `go-fox settings extensions` | Show currently excluded extensions |
| `go-fox settings extensions .json .exe` | Validate and save excluded extensions |

Global flags:

| Flag | Description |
|------|-------------|
| `--config <path>` | Path to the configuration file |
| `-h, --help` | Show help |
| `-v, --version` | Show version |

## How it works

1. Load and validate the configuration.
2. Assemble all services and dependencies.
3. Check that Google Drive is reachable (`Ping`) with a 5-second timeout.
4. Recursively walk `source_dir`, skipping excluded extensions.
5. Create a ZIP archive concurrently while preserving relative paths.
6. Open the archive and upload it to Google Drive.
7. Close the log file and resources.

If any step fails, the error is logged and returned.

## Development

```bash
go test ./... -race -count=1
go vet ./...
gofmt -l .
go build ./...
```

Cross-compilation example:

```bash
GOOS=windows GOARCH=amd64 go build -o go-fox.exe .
```

## License

See the `LICENSE` file.
