package cleanup

import (
	"context"
	"log"
	"time"

	"github.com/jeffding/obvilys/internal/db"
	"github.com/jeffding/obvilys/internal/storage"
)

func Start(ctx context.Context, interval time.Duration, database *db.Store, store storage.Storage) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				paths, err := database.DeleteExpired()
				if err != nil {
					log.Printf("cleanup error: %v", err)
					continue
				}
				for _, p := range paths {
					if err := store.Delete(p); err != nil {
						log.Printf("failed to delete file %s: %v", p, err)
					}
				}
				if len(paths) > 0 {
					log.Printf("cleanup: removed %d expired files", len(paths))
				}
			}
		}
	}()
}
