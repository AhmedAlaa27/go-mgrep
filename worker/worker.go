package worker

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"

	"github.com/AhmedAlaa27/go-mgrep/worklist"
)

// Result is a single match or an error. It is the ONLY thing main prints.
type Result struct {
	Path    string
	LineNum int
	Line    string
	Err     error
}

// Pool starts n workers that read entries, plus one closer goroutine.
// It returns the results channel, which is closed once every worker is done.
//
// Each worker loops until entries is closed or ctx is cancelled. Error entries
// are forwarded as results; files are searched, and counted only if search reports
// they were actually searched (opened and not binary).
//
// Notes:
//   - Q: Why not a plain `for e := range entries`? range ignores ctx: after Ctrl+C the
//     worker keeps draining buffered entries, and only stops once the walker closes the channel.
//   - Q: Should a file that failed to open count as "searched"? No it shouldn't.
//   - Q: Why must the closer run in its own goroutine and not in Pool or main directly?
//     Because wg.Wait() blocks until all workers are done, and we need to return results
//     immediately so main can start reading from it. Waiting in Pool would also deadlock:
//     workers block on a full results channel that nobody is receiving from yet.
func Pool(ctx context.Context, n int, query string, entries <-chan worklist.Entry, counter *worklist.Counter) <-chan Result {
	results := make(chan Result, n)
	var wg sync.WaitGroup

	for id := range n {
		wg.Add(1)
		// Since Go 1.22 each iteration has its own `id`, so every goroutine sees its own value.
		go func() {
			defer wg.Done()
			log.Printf("worker %d: start", id)
			for {
				select {
				case <-ctx.Done():
					log.Printf("worker %d: cancelled, exit", id)
					return
				case e, ok := <-entries:
					if !ok {
						log.Printf("worker %d: entries closed, exit", id)
						return
					}
					if e.Err != nil {
						select {
						case results <- Result{Path: e.Path, Err: e.Err}:
						case <-ctx.Done():
							return
						}
						continue
					}
					log.Printf("worker %d: search %s", id, e.Path)
					if search(ctx, e.Path, query, results) {
						counter.Inc()
					}
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		log.Printf("closer: all %d workers done, closing results", n)
		close(results)
	}()
	return results
}

// search scans one file line by line and sends a Result for every line that contains query.
// It reports whether the file was searched: false if it could not be opened or is binary.
//
// A file is treated as binary when its first 512 bytes contain a NUL byte (the same idea grep uses).
// Errors returned to main always include the path, so main only prints r.Err.
//
// Every send selects on ctx.Done(), so a cancelled search never blocks on a full results channel.
// Each line also checks ctx.Err(), so Ctrl+C stops a long scan even when nothing matches.
// After the loop, scanner.Err() reports read errors and bufio.ErrTooLong (lines over 64KB).
//
// Notes:
//   - Q: Why defer f.Close() after the error check, not before it? If Open fails there is no
//     file to close (f is nil). Only defer the cleanup of a resource you actually acquired.
//   - Q: Do line numbers start at 0 or 1? 1, like editors and grep. lineNum starts at 0 and is
//     incremented at the top of the loop, so the first line read is line 1.
func search(ctx context.Context, path, query string, results chan<- Result) bool {
	f, err := os.Open(path)
	if err != nil {
		select {
		case results <- Result{Path: path, Err: err}:
		case <-ctx.Done():
		}
		return false
	}
	defer f.Close()

	// Peek looks ahead without consuming, so the scanner still starts at byte 0.
	// Its error is ignored on purpose: a short file returns io.EOF together with the bytes it has,
	// and a real read error is kept by br and comes back through scanner.Err().
	br := bufio.NewReader(f)
	if head, _ := br.Peek(512); bytes.IndexByte(head, 0) != -1 {
		log.Printf("search: skip binary %s", path)
		return false
	}

	scanner := bufio.NewScanner(br)
	lineNum := 0
	for scanner.Scan() {
		if ctx.Err() != nil {
			return true
		}
		lineNum++
		line := scanner.Text()
		if !strings.Contains(line, query) {
			continue
		}
		select {
		case results <- Result{Path: path, LineNum: lineNum, Line: line}:
		case <-ctx.Done():
			return true
		}
	}
	if err := scanner.Err(); err != nil {
		select {
		// Scanner errors (e.g. bufio.ErrTooLong) don't carry the path, so add it.
		case results <- Result{Path: path, Err: fmt.Errorf("%s: %w", path, err)}:
		case <-ctx.Done():
		}
	}
	return true
}
