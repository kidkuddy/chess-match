package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/notnil/chess"
)

func serverURL() string {
	u := os.Getenv("CHESS_SERVER")
	if u == "" {
		u = "http://localhost:8080"
	}
	return strings.TrimRight(u, "/")
}

func playerToken() (string, error) {
	t := os.Getenv("CHESS_TOKEN")
	if t == "" {
		return "", fmt.Errorf("CHESS_TOKEN not set")
	}
	return t, nil
}

func runState(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", serverURL()+"/state", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var st stateResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return err
	}
	return renderClientState(os.Stdout, &st)
}

func runMove(ctx context.Context, uci string) error {
	tok, err := playerToken()
	if err != nil {
		return err
	}
	body := strings.NewReader("uci=" + url.QueryEscape(uci))
	req, err := http.NewRequestWithContext(ctx, "POST", serverURL()+"/move", body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Player-Token", tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var st stateResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return err
	}
	return renderClientState(os.Stdout, &st)
}

func runReset(ctx context.Context) error {
	tok, err := playerToken()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", serverURL()+"/reset", nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Player-Token", tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var st stateResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		return err
	}
	return renderClientState(os.Stdout, &st)
}

func runPGN(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, "GET", serverURL()+"/pgn", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	_, err = io.Copy(os.Stdout, resp.Body)
	return err
}

func renderClientState(w io.Writer, st *stateResponse) error {
	fmt.Fprintln(w, "fen:", st.FEN)
	fmt.Fprintln(w, "turn:", st.Turn)
	fmt.Fprintln(w, "last:", st.Last)
	fmt.Fprintln(w, "status:", st.Status)
	if st.Outcome != "" {
		fmt.Fprintln(w, "outcome:", st.Outcome)
	}
	fmt.Fprintln(w, "ply:", st.PlyCount)
	fmt.Fprintln(w, "legal:", strings.Join(st.Legal, " "))
	fmt.Fprintln(w)

	fn, err := chess.FEN(st.FEN)
	if err != nil {
		return nil
	}
	g := chess.NewGame(fn)
	fmt.Fprint(w, g.Position().Board().Draw())
	return nil
}
