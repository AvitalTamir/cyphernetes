---
sidebar_position: 1
---

# Installation

Try the [playground](/playground) in your browser. For the CLI, [local web client](./web-client/queries.md) or MCP server, install the `cyphernetes` binary.

import Tabs from '@theme/Tabs';
import TabItem from '@theme/TabItem';

<Tabs>
<TabItem value="homebrew" label="Homebrew" default>

On macOS or Linux, run

```bash
brew install cyphernetes
```

</TabItem>
<TabItem value="go" label="Go">

```bash
go install github.com/avitaltamir/cyphernetes/cmd/cyphernetes@latest
```

Make sure your Go bin directory is on `PATH`.

</TabItem>
<TabItem value="binary" label="Download">

Choose the [latest release](https://github.com/AvitalTamir/cyphernetes/releases/latest) for your operating system and CPU. The files use `darwin` for macOS, `amd64` for x86-64 and `arm64` for Apple silicon or 64-bit ARM.

On macOS or Linux, make the file executable and put it on your `PATH`. For example, on Linux x86-64, run

```bash
chmod +x cyphernetes-linux-amd64
sudo mv cyphernetes-linux-amd64 /usr/local/bin/cyphernetes
```

On Windows, rename the download to `cyphernetes.exe` and move it to a directory on your `PATH`.

</TabItem>
<TabItem value="source" label="Build from source">

The repository includes the compiled web client. To build the CLI with Go 1.24 or later, run

```bash
git clone https://github.com/avitaltamir/cyphernetes.git
cd cyphernetes
go build -o cyphernetes ./cmd/cyphernetes
./cyphernetes --version
```

Use the full path to the binary in your MCP configuration.

</TabItem>
</Tabs>

## Verifying the installation

```bash
cyphernetes --version
```

## Running Cyphernetes

Save [shop.yaml](/playground/shop.yaml) and run a query without connecting to Kubernetes.

```bash
cyphernetes query -f shop.yaml 'MATCH (s:Service) WHERE NOT (s)->(:Pod) RETURN s.spec.selector'
```

The result shows the `checkout` Service with a misspelled selector. Open the same file with `cyphernetes web -f shop.yaml` or [connect your agent](./mcp.md). To use the current Kubernetes context, omit `-f` or start [the shell](./cli.md#shell).
