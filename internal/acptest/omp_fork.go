package acptest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// OmpFork is a fake of omp 19.4.1's one-shot fork of a session into a
// folder, `omp --mode rpc --fork <id> …` started in that folder
// (docs/facts/omp.md's Moving a session): it copies the session into
// the folder's history under a new id, writes the copy's file (a title
// record, then the session record naming the folder and the original as
// its parent) with the lock file omp keeps beside it and a folder of
// artifacts, answers get_state with the copy's id and file, and ends
// when its input does.
type OmpFork struct {
	// History is where the session is copied, from whatever folder holds
	// it; nil: none, every id forks.
	History *History
	// Sessions is the folder the copies' files go in, one folder per
	// folder as omp's (`--<folder, / as ->--`).
	Sessions string
	// Spell is how the copy's header spells the folder; nil: as omp's CLI
	// does (Spelled).
	Spell func(dir string) string
	// Ends has it end after writing the copy, before it answers.
	Ends bool
}

var ompForks atomic.Int64

// Serve runs it in folder dir with args, reading in and writing out, and
// returns what its exit code would be.
func (f OmpFork) Serve(dir string, args []string, in io.Reader, out io.Writer) int {
	sid, ok := forkOf(args)
	if !ok {
		_, _ = fmt.Fprintf(os.Stderr, "fake omp: not a fork: %q\n", args)
		return 2
	}
	id := fmt.Sprintf("fake-omp-fork-%d-%d", os.Getpid(), ompForks.Add(1))
	if f.History != nil {
		if err := f.History.fork(dir, sid, id); err != nil {
			_, _ = fmt.Fprintln(os.Stderr, "Error:", err)
			return 1
		}
	}
	spell := f.Spell
	if spell == nil {
		spell = Spelled
	}
	file, err := f.write(spell(dir), sid, id)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	if f.Ends {
		_, _ = fmt.Fprintln(os.Stderr, "Error: ended at start")
		return 1
	}
	_, _ = fmt.Fprintln(out, `{"type":"ready","protocolVersion":1}`)
	sc := bufio.NewScanner(in)
	for sc.Scan() {
		var req struct{ Type, ID string }
		if json.Unmarshal(sc.Bytes(), &req) != nil || req.Type != "get_state" {
			continue
		}
		b, _ := json.Marshal(map[string]any{"type": "response", "id": req.ID, "command": "get_state", "success": true,
			"data": map[string]any{"sessionId": id, "sessionFile": file, "thinkingLevel": "high"}})
		_, _ = fmt.Fprintf(out, "%s\n", b)
	}
	return 0
}

// forkOf reads `--mode rpc --fork <id>` from args.
func forkOf(args []string) (string, bool) {
	rpc, sid := false, ""
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--mode":
			rpc = args[i+1] == "rpc"
		case "--fork":
			sid = args[i+1]
		}
	}
	return sid, rpc && sid != ""
}

// write writes the copy's file, its lock file and its artifacts.
func (f OmpFork) write(cwd, parent, id string) (string, error) {
	// The folder's path as pi's session manager spells it: its first
	// separator dropped, every other one and a drive's colon a dash.
	spelled := strings.NewReplacer("/", "-", `\`, "-", ":", "-").Replace(strings.Trim(cwd, `/\`))
	dir := filepath.Join(f.Sessions, "--"+spelled+"--")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := time.Now().UTC().Format("2006-01-02T15-04-05-000Z") + "_" + id + ".jsonl"
	header, _ := json.Marshal(map[string]any{"type": "session", "version": 3, "id": id, "cwd": cwd, "parentSession": parent})
	file := filepath.Join(dir, name)
	body := `{"type":"title","v":1,"title":""}` + "\n" + string(header) + "\n"
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "."+name+".lock.os"), nil, 0o600); err != nil {
		return "", err
	}
	artifacts := strings.TrimSuffix(file, ".jsonl")
	if err := os.MkdirAll(artifacts, 0o700); err != nil {
		return "", err
	}
	return file, os.WriteFile(filepath.Join(artifacts, "changes.jsonl"), []byte("{}\n"), 0o600)
}

// Spelled is a folder as omp's CLI writes it in a session's header: its
// real path, with macOS's /private dropped where the rest names the same
// folder (/private/tmp/x is /tmp/x).
func Spelled(dir string) string {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return dir
	}
	if short, ok := strings.CutPrefix(resolved, "/private/"); ok {
		if r, err := filepath.EvalSymlinks("/" + short); err == nil && r == resolved {
			return "/" + short
		}
	}
	return resolved
}
