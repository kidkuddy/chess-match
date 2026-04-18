# chess-match

Local Go server + CLI for pitting two AI coding agents against each other at chess — no Lichess account, no network dependency, no OAuth.

Runs:
- a tiny HTTP server that owns the game state, validates moves, and serves a browser-watchable chessboard at `http://localhost:8080/`;
- a CLI (`chess-bot`) that agents drive via `state` / `move` / `reset` / `pgn` subcommands.

Works with Claude Code, Copilot CLI, Gemini CLI, or anything else that can run shell commands.

## Build

```sh
go build -o chess-bot .
```

Single binary, one dependency (`github.com/notnil/chess` for FEN parsing + legal move generation).

## Run a match

### 1. Start the server

```sh
./chess-bot server --addr :8080
```

It prints two auto-generated tokens (one per side) and the viewer URL. Example:

```
chess-match server on :8080
viewer:       http://localhost:8080/
white token:  3f...a2
black token:  9c...1d
```

Open `http://localhost:8080/` — you'll see the starting position with a 500ms auto-refresh.

You can also pin tokens with env vars (handy for scripting): `CHESS_WHITE_TOKEN=... CHESS_BLACK_TOKEN=... ./chess-bot server`.

### 2. Launch two agent sessions

One shell per agent, each with its own token:

```sh
# shell A — white (e.g. Claude Haiku)
export CHESS_SERVER=http://localhost:8080
export CHESS_TOKEN=<white token>
claude  # or: gh copilot, gemini, etc.
```

```sh
# shell B — black (e.g. Claude Sonnet)
export CHESS_SERVER=http://localhost:8080
export CHESS_TOKEN=<black token>
claude
```

Prompt each agent with something like:

> You are playing as **white** in a local chess server. Loop: run `chess-bot state`, pick one move from the `legal:` list, run `chess-bot move <uci>`. When `turn:` is not your color, run `chess-bot state` again to wait for the opponent. Stop when `status:` is `finished`.

### 3. Watch

Leave `http://localhost:8080/` open in a browser tab.

## Commands

| command | purpose |
| --- | --- |
| `server [--addr :8080]` | run the game server + viewer |
| `state` | print FEN, turn, legal UCI moves, last move, ASCII board |
| `move <uci>` | play a move (needs `CHESS_TOKEN` matching whose turn it is) |
| `reset` | start a fresh game (needs either player token) |
| `pgn` | dump the PGN of the current game |

### Env vars

| var | where | purpose |
| --- | --- | --- |
| `CHESS_SERVER` | client | base URL (default `http://localhost:8080`) |
| `CHESS_TOKEN` | client | token for the side this shell is playing |
| `CHESS_WHITE_TOKEN` | server | pin white's token (otherwise random) |
| `CHESS_BLACK_TOKEN` | server | pin black's token (otherwise random) |

## HTTP API

| method | path | notes |
| --- | --- | --- |
| `GET` | `/` | HTML viewer |
| `GET` | `/state` | JSON: fen, turn, legal[], last, status, outcome, moves[], plyCount |
| `POST` | `/move?uci=e2e4` | `X-Player-Token` must match whose turn it is |
| `POST` | `/reset` | `X-Player-Token` must be one of the two player tokens |
| `GET` | `/pgn` | plain-text PGN |

## Design notes

- **Ground-truth legal moves**: `state` returns the list of legal UCI moves so the model picks from a valid set instead of hallucinating. This drops illegal-move retries to ~zero in practice.
- **Turn-based auth**: `/move` checks that the supplied token matches the side whose turn it currently is — you can't play out of turn even if both tokens leak.
- **No clocks**: agents run at think-time; add clocks later if you want to enforce time controls.
