# Proxy

![CI](https://github.com/peepsii/proxy/actions/workflows/ci.yml/badge.svg)
![CodeQL](https://github.com/peepsii/proxy/actions/workflows/codeql.yml/badge.svg)
![GitHub Release](https://img.shields.io/github/v/release/mecperspicace/proxy)
![GitHub License](https://img.shields.io/github/license/mecperspicace/proxy?color=%233889c4)
![GitHub last commit](https://img.shields.io/github/last-commit/mecperspicace/proxy?color=%233889c4)
![GitHub Downloads (all assets, all releases)](https://img.shields.io/github/downloads/mecperspicace/proxy/total?color=%233889c4)


A fast, lightweight proxy written in Golang that supports authentication and custom listening ports.

## Features

- Proxy for HTTP and HTTPS requests
- Multi-user authentication
- Customizable configuration via JSON file
- Logging of incoming requests with client IP address
- Management of HTTPS connections via tunneling
- Customizable listening port

## Configuration

The program uses a `config.json` configuration file to define operating parameters. Here's an example of configuration:

```json
{
    "port": "8080",
    "users": [
        {
            "username": "username",
            "password": "password"
        }
    ]
}
```

If the `config.json` file does not exist when the program is launched, a file with default values will be created automatically.

## Usage

### Download latest release

1. Visite https://github.com/mecperspicace/proxy/releases and download the file corresponding to your operating system.
2. Run the file and edit `config.json`

### Run from source

1. Make sure Go is installed on your system.
2. Clone this repository with `git clone https://github.com/mecperspicace/proxy.git`.
3. Open folder with `cd proxy`.
4. Run the program with the command: `go run .`.
5. The proxy will start listening on the port specified in the configuration.

### Command-line flags

| Flag      | Default       | Description                          |
|-----------|---------------|--------------------------------------|
| `-config` | `config.json` | Path to the JSON configuration file. |
| `-debug`  | `false`       | Enable debug logging.                |

The proxy shuts down gracefully on `SIGINT` / `SIGTERM`.

## Project layout

| File        | Content                                                                 |
|-------------|-------------------------------------------------------------------------|
| `main.go`   | Entry point: flags, HTTP server setup and graceful shutdown.            |
| `config.go` | Configuration loading, validation and default file creation.            |
| `auth.go`   | `Proxy-Authorization` Basic authentication middleware.                  |
| `proxy.go`  | HTTP forwarding (`handleHTTP`) and HTTPS tunneling (`handleTunneling`). |

## HTTPS request management

The proxy handles HTTPS requests using the tunneling method:

1. The client sends a CONNECT request to the proxy.
2. The proxy establishes a TCP connection with the destination server (`502 Bad Gateway` if it fails).
3. If the connection is successful, the proxy replies to the client with `200 Connection Established`.
4. The proxy then relays data bidirectionally between client and server until one side closes.

## Customize listening port

The listening port can be customized by modifying the “port” value in the `config.json` file.

## Security

- Credentials are compared in constant time (SHA-256 digests + `crypto/subtle`), and every configured user is checked so timing does not leak which one matched.
- Authentication is required for all requests.
- Hop-by-hop headers, including `Proxy-Authorization`, are stripped before forwarding: your proxy credentials are never sent to the destination.
- The client IP written in logs comes from the TCP connection only; `X-Forwarded-For` / `X-Real-IP` are ignored because clients can spoof them.
- The generated `config.json` is created with `0600` permissions, and a warning is logged while the default credentials are in use.
- The server sets a `ReadHeaderTimeout` to mitigate slowloris attacks.

## Development

```bash
make lint   # go vet + golangci-lint
make test   # tests with the race detector
make cover  # coverage report
make build  # cross-compile into ./build
```

Continuous integration (GitHub Actions) runs on every push and pull request:

- **Lint**: `go mod tidy` check, `go vet`, `golangci-lint` (see `.golangci.yml`) and `shellcheck`.
- **Test**: `go test -race` on Linux, macOS and Windows with the two latest Go versions.
- **Build**: cross-compilation of every release target.
- **Vulnerability check**: `govulncheck`.
- **CodeQL**: static security analysis, also run weekly.

Dependabot keeps Go modules and GitHub Actions up to date.

## Warning

This proxy is designed for educational and testing purposes. It is not recommended for production use without a thorough security review and appropriate modifications.

## Contribution

Contributions are welcome! Feel free to open an issue or submit a pull request for any improvement or bug fix.

