package db

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
)

// Queries running at once must leave their connections for the next ones:
// opening one again costs far more than the query.
func TestOpenKeepsConnections(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.conn.Close()
	for range 5 {
		var started, done sync.WaitGroup
		release := make(chan struct{})
		for range keptConnections {
			started.Add(1)
			done.Add(1)
			go func() {
				defer done.Done()
				rows, err := store.conn.QueryContext(context.Background(), "SELECT 1")
				started.Done()
				if err != nil {
					t.Error(err)
					return
				}
				defer rows.Close()
				<-release
			}()
		}
		started.Wait()
		close(release)
		done.Wait()
	}
	if stats := store.conn.Stats(); stats.MaxIdleClosed != 0 {
		t.Errorf("%d connections closed for being idle, want none", stats.MaxIdleClosed)
	}
}
