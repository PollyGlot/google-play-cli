# Serving the agent skills over MCP

gplay has no `gplay mcp` command. Agents run the CLI and get its skills from
`gplay install-skills` or `npx skills add`.

## Why this is out of scope

- The MCP Skills extension is in beta in Claude Code, and no second client
  loads skills through it.
- In a trial on 2026-12-22, one agent with `--help` alone and one with the
  installed skills completed the same five release tasks out of six, and both
  stopped on the same misleading output (#1046). The channel was not the limit.
- Google hosts its own MCP server for the vitals API.

Worth reopening when the extension leaves beta in one client and a second
client supports it.

## Prior requests

- #931: "Explore serving the agent skills over MCP (gplay mcp)"
