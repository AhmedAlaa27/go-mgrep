package worklist

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// Entry is one file discovered by Walk.
// If a directory could not be read, Err is set and Path holds that directory.
// Workers forward such entries to the results channel unchanged.
type Entry struct {
	Path string
	Err  error
}

// Counter counts files searched. Every worker increments it concurrently,
// so all access to n must go through mu.
type Counter struct {
	n  int
	mu sync.Mutex
}

// Inc adds one to the counter.
// Q: Why a pointer receiver? What would a value receiver lock? Because we want to mutate the Counter, not a copy of it.
func (c *Counter) Inc() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
}

// Value returns the current count.
func (c *Counter) Value() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

// Walk is a generator. It starts ONE goroutine that walks root recursively
// and sends every file it finds on the returned channel.
// If root is a regular file, it is the only entry sent. A missing or non-regular
// root is sent as an error entry.
// Q: Why return `<-chan Entry` and not `chan Entry`? Because it's a read-only channel, and we don't want the caller to be able to close it or send to it.
func Walk(ctx context.Context, root string, buf int) <-chan Entry {
	out := make(chan Entry, buf)
	go func() {
		defer func() {
			log.Printf("walker: done, closing entries")
			close(out)
		}()
		log.Printf("walker: start at %s", root)
		// os.Stat follows symlinks, so a root that links to a file or directory still works.
		info, err := os.Stat(root)
		if err == nil && info.IsDir() {
			walk(ctx, root, out)
			return
		}
		if err == nil && !info.Mode().IsRegular() {
			err = fmt.Errorf("%s: not a regular file", root)
		}
		// Single send covers both cases: a regular file (err == nil) or an error entry.
		select {
		case out <- Entry{Path: root, Err: err}:
		case <-ctx.Done():
		}
	}()
	return out
}

// walk sends every file under dir on out, recursing into subdirectories.
func walk(ctx context.Context, dir string, out chan<- Entry) {
	log.Printf("walker: enter %s", dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		select {
		case out <- Entry{Path: dir, Err: err}:
		case <-ctx.Done():
		}
		return
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			log.Printf("walker: cancelled in %s", dir)
			return
		}
		path := filepath.Join(dir, entry.Name())
		switch {
		case entry.IsDir():
			walk(ctx, path, out)
		case entry.Type().IsRegular():
			select {
			case out <- Entry{Path: path}:
				log.Printf("walker: queued %s", path)
			case <-ctx.Done():
				log.Printf("walker: cancelled while queueing %s", path)
				return
			}
		default:
			log.Printf("walker: skip non-regular %s (%s)", path, entry.Type())
		}
	}
}
