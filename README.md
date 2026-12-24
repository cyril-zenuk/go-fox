# go-fox

`go-fox` is a CLI app written in Go that lets you send your files to your cloud from the terminal without a GUI.

## Current status

The project is at an early stage and is structured around a CLI skeleton and a core service:

- Cobra commands are registered: `run`, `log`, and `settings`.
- Command handlers are placeholders that only print which command was called.
- The core workflow (`Ping` → `Walk` → archive → `Upload`) is implemented in `internal/core`.
- The `internal/ports` package defines interfaces for external adapters (API, archiver, walker, logger); concrete adapters are not implemented yet, so `core` is not wired to the CLI commands.

## Requirements

- [Go](https://go.dev/dl/) 1.27+

## Build and run

```bash
git clone https://github.com/cyril-zenuk/go-fox.git
cd go-fox

go build -o go-fox .
./go-fox --help
```

Or run directly without building:

```bash
go run . --help
```

## Usage

```bash
go-fox run
go-fox log
go-fox settings
```

Available commands:

| Command    | Description                                  |
|------------|----------------------------------------------|
| `run`      | Start the file archiving and upload flow     |
| `log`      | View application logs                        |
| `settings` | Manage application settings                  |

Global flags:

| Flag           | Description                  |
|----------------|------------------------------|
| `-t, --toggle` | Help message for toggle      |

At the moment the commands are templates and print placeholder output such as `run called`.

## How it works

The core flow is defined in `internal/core`:

1. Check that the remote storage API is reachable (`Ping`) with a 5-second timeout.
2. Walk the filesystem and collect file paths (`Walker.Walk`).
3. Create an archive from the collected paths (`Archiver.Start`).
4. Open the archive file.
5. Upload the archive to the remote storage (`API.Upload`).

If any step fails, the error is logged and returned.


## Development

```bash
go build ./...   # build all packages
go vet ./...     # static checks
gofmt -l .       # check formatting
```

## License

See the `LICENSE` file.
