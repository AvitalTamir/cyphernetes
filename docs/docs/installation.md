---
sidebar_position: 2
---

# Installation

The [playground](/playground) runs in your browser without installing anything. To use the MCP server, CLI or local web client, install the binary.

The v1 examples in this branch require a build from the same checkout until v1 is released. From the repository root, run `go build -o ./cyphernetes ./cmd/cyphernetes` and use the absolute path to that binary in your MCP configuration. The release channels below install the latest published version.

import Tabs from '@theme/Tabs';
import TabItem from '@theme/TabItem';

<Tabs>
<TabItem value="homebrew" label="Homebrew" default>

The easiest way to install Cyphernetes on macOS or Linux is via Homebrew:

```bash
brew install cyphernetes
```

</TabItem>
<TabItem value="goGet" label="Using Go">
```bash
   go install github.com/avitaltamir/cyphernetes/cmd/cyphernetes@latest
```
</TabItem>
<TabItem value="binary" label="Binary Download">

You can download the pre-compiled binary for your operating system:

<h3>Linux</h3>
```bash
# For AMD64
curl -LO https://github.com/avitaltamir/cyphernetes/releases/latest/download/cyphernetes-linux-amd64
chmod +x cyphernetes-linux-amd64
sudo mv cyphernetes-linux-amd64 /usr/local/bin/cyphernetes

# For ARM64
curl -LO https://github.com/avitaltamir/cyphernetes/releases/latest/download/cyphernetes-linux-arm64
chmod +x cyphernetes-linux-arm64
sudo mv cyphernetes-linux-arm64 /usr/local/bin/cyphernetes
```

<h3>macOS</h3>
```bash
# For AMD64
curl -LO https://github.com/avitaltamir/cyphernetes/releases/latest/download/cyphernetes-darwin-amd64
chmod +x cyphernetes-darwin-amd64
sudo mv cyphernetes-darwin-amd64 /usr/local/bin/cyphernetes

# For ARM64 (Apple Silicon)
curl -LO https://github.com/avitaltamir/cyphernetes/releases/latest/download/cyphernetes-darwin-arm64
chmod +x cyphernetes-darwin-arm64
sudo mv cyphernetes-darwin-arm64 /usr/local/bin/cyphernetes
```

<h3>Windows</h3>
Download the latest Windows binary from our [releases page](https://github.com/avitaltamir/cyphernetes/releases/latest).

</TabItem>
<TabItem value="source" label="Build from Source">

To build Cyphernetes from source, you'll need:

- Go (Latest)
- Make
- NodeJS (Latest)
- pnpm (9+)

```bash
# Clone the repository
git clone https://github.com/avitaltamir/cyphernetes.git

# Navigate to the project directory
cd cyphernetes

# Build the project
make

# The binary will be available in the dist/ directory
sudo mv dist/cyphernetes /usr/local/bin/cyphernetes
```

</TabItem>
</Tabs>

## Verifying the Installation

After installation, verify that Cyphernetes is working correctly:

```bash
cyphernetes --version
```

## Running Cyphernetes

Start with [read-only MCP setup](./mcp.md) for an agent, or use one of these commands for a cluster you can access.

1. **Web Interface**
   ```bash
   cyphernetes web
   ```
   Then open the printed local URL.

2. **Interactive Shell**
   ```bash
   cyphernetes shell
   ```

3. **Single Query**
   ```bash
   cyphernetes query "MATCH (p:Pod) RETURN p"
   ``` 