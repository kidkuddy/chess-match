package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/notnil/chess"
)

//go:embed viewer.html
var viewerFS embed.FS

type MoveRecord struct {
	UCI string    `json:"uci"`
	SAN string    `json:"san"`
	By  string    `json:"by"`
	At  time.Time `json:"at"`
}

type stateResponse struct {
	FEN      string       `json:"fen"`
	Turn     string       `json:"turn"`
	Legal    []string     `json:"legal"`
	Last     string       `json:"last"`
	Status   string       `json:"status"`
	Outcome  string       `json:"outcome"`
	Moves    []MoveRecord `json:"moves"`
	PlyCount int          `json:"plyCount"`
}

type Server struct {
	mu       sync.Mutex
	game     *chess.Game
	moves    []MoveRecord
	whiteTok string
	blackTok string
}

func NewServer(whiteTok, blackTok string) *Server {
	return &Server{
		game:     chess.NewGame(),
		whiteTok: whiteTok,
		blackTok: blackTok,
	}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /state", s.handleState)
	mux.HandleFunc("POST /move", s.handleMove)
	mux.HandleFunc("POST /reset", s.handleReset)
	mux.HandleFunc("GET /pgn", s.handlePGN)
	return mux
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	b, err := viewerFS.ReadFile("viewer.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(b)
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, s.stateLocked())
}

func (s *Server) handleMove(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uci := strings.TrimSpace(r.Form.Get("uci"))
	if uci == "" {
		http.Error(w, "missing uci (use ?uci=e2e4 or form body)", 400)
		return
	}
	tok := r.Header.Get("X-Player-Token")

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.game.Outcome() != chess.NoOutcome {
		http.Error(w, "game is over", 409)
		return
	}

	pos := s.game.Position()
	currentTurn := pos.Turn()
	expected := s.whiteTok
	if currentTurn == chess.Black {
		expected = s.blackTok
	}
	if tok == "" || tok != expected {
		http.Error(w, "unauthorized (wrong token for current side)", 401)
		return
	}

	uciN := chess.UCINotation{}
	mv, err := uciN.Decode(pos, uci)
	if err != nil {
		http.Error(w, "invalid uci: "+err.Error(), 400)
		return
	}
	san := chess.AlgebraicNotation{}.Encode(pos, mv)
	if err := s.game.Move(mv); err != nil {
		http.Error(w, "illegal move: "+err.Error(), 400)
		return
	}
	by := "white"
	if currentTurn == chess.Black {
		by = "black"
	}
	rec := MoveRecord{UCI: uci, SAN: san, By: by, At: time.Now()}
	s.moves = append(s.moves, rec)
	log.Printf("ply %d: %s plays %s (%s)", len(s.moves), by, san, uci)
	writeJSON(w, s.stateLocked())
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	tok := r.Header.Get("X-Player-Token")
	if tok == "" || (tok != s.whiteTok && tok != s.blackTok) {
		http.Error(w, "unauthorized", 401)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.game = chess.NewGame()
	s.moves = nil
	log.Printf("game reset")
	writeJSON(w, s.stateLocked())
}

func (s *Server) handlePGN(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/x-chess-pgn")
	io.WriteString(w, s.game.String())
}

func (s *Server) stateLocked() stateResponse {
	pos := s.game.Position()
	turn := "white"
	if pos.Turn() == chess.Black {
		turn = "black"
	}
	uciN := chess.UCINotation{}
	legal := make([]string, 0, len(s.game.ValidMoves()))
	for _, m := range s.game.ValidMoves() {
		legal = append(legal, uciN.Encode(pos, m))
	}
	last := ""
	if n := len(s.moves); n > 0 {
		last = s.moves[n-1].UCI
	}
	status := "ongoing"
	outcome := ""
	switch s.game.Outcome() {
	case chess.WhiteWon:
		status, outcome = "finished", "white"
	case chess.BlackWon:
		status, outcome = "finished", "black"
	case chess.Draw:
		status, outcome = "finished", "draw"
	}
	return stateResponse{
		FEN:      s.game.FEN(),
		Turn:     turn,
		Legal:    legal,
		Last:     last,
		Status:   status,
		Outcome:  outcome,
		Moves:    append([]MoveRecord(nil), s.moves...),
		PlyCount: len(s.moves),
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func runServer(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("server", flag.ExitOnError)
	addr := fs.String("addr", ":8080", "listen address")
	whiteFlag := fs.String("white-token", "", "white's auth token (defaults to $CHESS_WHITE_TOKEN or random)")
	blackFlag := fs.String("black-token", "", "black's auth token (defaults to $CHESS_BLACK_TOKEN or random)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	whiteTok := firstNonEmpty(*whiteFlag, os.Getenv("CHESS_WHITE_TOKEN"), randomToken())
	blackTok := firstNonEmpty(*blackFlag, os.Getenv("CHESS_BLACK_TOKEN"), randomToken())

	srv := NewServer(whiteTok, blackTok)

	hs := &http.Server{
		Addr:    *addr,
		Handler: srv.Routes(),
	}

	fmt.Printf("chess-match server on %s\n", *addr)
	fmt.Printf("viewer:       http://localhost%s/\n", displayAddr(*addr))
	fmt.Printf("white token:  %s\n", whiteTok)
	fmt.Printf("black token:  %s\n", blackTok)
	fmt.Println()
	fmt.Println("in each agent's shell:")
	fmt.Printf("  export CHESS_SERVER=http://localhost%s\n", displayAddr(*addr))
	fmt.Printf("  export CHESS_TOKEN=<one of the tokens above>\n")

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = hs.Shutdown(shutdownCtx)
	}()

	if err := hs.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func randomToken() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func displayAddr(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return addr
	}
	return addr
}
