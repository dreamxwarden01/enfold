package main

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoP256InTheCore is the grep gate of FORMAT Revision 3 (ruled
// 2026-12-07; the design study's step 2i): P-256 left the hardware slot
// for good, so no code under internal/ outside its tests calls
// ecdh.P256() or elliptic.P256(), names pivgo's AlgorithmEC256, or writes
// the literal 65, P-256's uncompressed point size, as a number. The one
// exception is the algorithm name map of internal/piv/slot.go, which names
// the algorithm a card reports so that a P-256 key is recognised and
// refused. The source is the evidence; it is read as Go tokens, so that a
// comment, which may tell the history, is never what trips it.
func TestNoP256InTheCore(t *testing.T) {
	allowed := map[string]map[string]bool{
		filepath.Join("internal", "piv", "slot.go"): {"AlgorithmEC256": true},
	}
	files := 0
	err := filepath.WalkDir("internal", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files++
		fset := token.NewFileSet()
		var s scanner.Scanner
		s.Init(fset.AddFile(path, -1, len(src)), src, nil, 0)
		var prev [2]string // the two tokens before this one
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			text := lit
			if text == "" {
				text = tok.String()
			}
			at := fset.Position(pos)
			switch {
			case tok == token.INT && lit == "65":
				t.Errorf("%s: the literal 65", at)
			case tok == token.IDENT && lit == "AlgorithmEC256" && !allowed[path]["AlgorithmEC256"]:
				t.Errorf("%s: AlgorithmEC256", at)
			case tok == token.IDENT && lit == "P256" && prev[1] == "." && (prev[0] == "ecdh" || prev[0] == "elliptic"):
				t.Errorf("%s: %s.P256", at, prev[0])
			}
			prev[0], prev[1] = prev[1], text
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 50 {
		t.Fatalf("only %d files read under internal/: the gate is not reading the core", files)
	}
}
