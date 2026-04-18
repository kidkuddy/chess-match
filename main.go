package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "server":
		err = runServer(ctx, args)
	case "state":
		err = runState(ctx)
	case "move":
		if len(args) != 1 {
			usage()
			os.Exit(2)
		}
		err = runMove(ctx, args[0])
	case "reset":
		err = runReset(ctx)
	case "pgn":
		err = runPGN(ctx)
	default:
		usage()
		os.Exit(2)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: chess-bot <command> [args]

server:
  server [--addr :8080]        run local game server + HTML viewer

client (hits $CHESS_SERVER, default http://localhost:8080):
  state                        FEN, turn, legal UCI moves, last move, ASCII board
  move <uci>                   play a move in UCI (e.g. e2e4, e7e8q); needs $CHESS_TOKEN
  reset                        start a new game (needs either player token)
  pgn                          print PGN of the current game

env:
  CHESS_SERVER                 base URL for client commands
  CHESS_TOKEN                  player token (white or black) for move/reset
  CHESS_WHITE_TOKEN            server-side: white's token (auto-generated if unset)
  CHESS_BLACK_TOKEN            server-side: black's token (auto-generated if unset)`)
}
