package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/AhmedAlaa27/go-mgrep/update"
	"github.com/AhmedAlaa27/go-mgrep/worker"
	"github.com/AhmedAlaa27/go-mgrep/worklist"
)

const usage = "usage: mgrep [-v] search_string search_dir\n       mgrep -version"

// version is set at build time with -ldflags "-X main.version=v1.2.3".
var version = "dev"

// Usage:
//
//	mgrep [-v] search_string search_dir
//	mgrep -version
//
// Matches go to stdout; errors and the summary go to stderr, so stdout stays safe to pipe.
// -v turns on pipeline logs (walker, workers, closer) on stderr, with microsecond timestamps.
//
// Notes:
//   - Q: Reject an empty query? Yes: strings.Contains(s, "") is always true, so it would print every line.
//   - Q: What if root is a file? It is searched alone (handled in worklist.Walk).
//   - Q: Where is os.Exit unsafe? Anywhere after `defer stop()`: os.Exit skips deferred calls.
//     The only os.Exit here runs before any defer exists.
//   - Q: Why pass &counter? Counter holds a sync.Mutex. A copy would lock its own mutex and
//     count into its own n, so workers would not share one counter (go vet copylocks flags it).
//   - Q: Is reading the counter after the range a race? No. Every Inc happens before its
//     worker's wg.Done → wg.Wait returns → close(results) → range ends → Value. That chain
//     orders every write before the read. Value still locks, which is cheap and always safe.
//   - Logs come from many goroutines at once, yet lines never interleave: log.Logger guards
//     every write with its own mutex.
//   - The update check runs in its own goroutine, alongside the search, so it usually costs
//     nothing. Its channel has a buffer of 1 so the goroutine can always send and exit, even if
//     main never receives. main's receive at the end waits at most ~1s (the check's HTTP
//     timeout), and only on the once-a-day run that actually goes to the network.
func main() {
	verbose := flag.Bool("v", false, "log pipeline activity to stderr")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	flag.Parse()
	if *showVersion {
		fmt.Println("mgrep", resolveVersion())
		return
	}
	if flag.NArg() != 2 || flag.Arg(0) == "" {
		flag.Usage()
		os.Exit(2)
	}
	query, root := flag.Arg(0), flag.Arg(1)

	log.SetFlags(log.Lmicroseconds)
	if !*verbose {
		log.SetOutput(io.Discard)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	notice := make(chan string, 1)
	go func() { notice <- update.Check(ctx, resolveVersion()) }()

	n := runtime.NumCPU()
	log.Printf("main: search %q in %s with %d workers", query, root, n)

	var counter worklist.Counter
	entries := worklist.Walk(ctx, root, n)
	results := worker.Pool(ctx, n, query, entries, &counter)

	for r := range results {
		if r.Err != nil {
			fmt.Fprintln(os.Stderr, r.Err)
			continue
		}
		fmt.Printf("%s:%d: %s\n", r.Path, r.LineNum, r.Line)
	}
	log.Printf("main: results closed")

	fmt.Fprintf(os.Stderr, "%d files searched\n", counter.Value())
	if ctx.Err() != nil {
		fmt.Fprintln(os.Stderr, "search interrupted")
	}
	if msg := <-notice; msg != "" {
		fmt.Fprintln(os.Stderr, msg)
	}
}

// resolveVersion prefers the version stamped by the install script or release build
// (-ldflags "-X main.version=..."), then the module version `go install ...@v1.2.3` records,
// and falls back to "dev".
//
// Only a clean "vX.Y.Z" from build info is trusted. A plain `go build` in a checkout records a
// pseudo-version like v0.0.0-20261127171123-d3b793945baf+dirty, which is a dev build.
func resolveVersion() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		v := bi.Main.Version
		if strings.HasPrefix(v, "v") && !strings.ContainsAny(v, "-+") {
			return v
		}
	}
	return version
}
