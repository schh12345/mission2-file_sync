package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/schh12345/mission2-file_sync/internal/auth"
	"github.com/schh12345/mission2-file_sync/internal/config"
	"github.com/schh12345/mission2-file_sync/internal/db"
	"github.com/schh12345/mission2-file_sync/internal/filesync"
	"github.com/schh12345/mission2-file_sync/internal/httpx"
	"github.com/schh12345/mission2-file_sync/internal/user"
)

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	if err := db.Seed(ctx, pool, cfg.StorageNodes); err != nil {
		log.Fatal(err)
	}

	// Domain wiring
	userRepo := user.NewRepo(pool)
	userSvc := user.NewService(userRepo, cfg.JWTSecret)
	userHandler := user.NewHandler(userSvc)

	syncRepo := filesync.NewRepo(pool)
	syncSvc := filesync.NewService(syncRepo, cfg.StorageNodes, cfg.StagingDir, cfg.SSHPrivateKeyPath)
	syncHandler := filesync.NewHandler(syncRepo, syncSvc)

	// Optional background auto-sync ticker
	if cfg.AutoSyncSeconds > 0 {
		go func() {
			for range time.Tick(time.Duration(cfg.AutoSyncSeconds) * time.Second) {
				steps, _ := syncSvc.SyncAll(context.Background())
				for _, st := range steps {
					syncRepo.UpdateServerStatus(context.Background(), st.Server, st.Status)
					log.Printf("[auto_sync] server=%s status=%s", st.Server, st.Status)
				}
			}
		}()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/login", userHandler.Login)

	protected := http.NewServeMux()
	protected.HandleFunc("GET /api/me", userHandler.Me)
	protected.HandleFunc("GET /api/users", userHandler.List)
	protected.HandleFunc("GET /api/servers", syncHandler.ListServers)
	protected.HandleFunc("GET /api/servers/inspect", syncHandler.InspectServers)
	protected.HandleFunc("GET /api/folders", syncHandler.ListFolders)
	protected.HandleFunc("POST /api/folders", syncHandler.CreateFolder)
	protected.HandleFunc("PUT /api/folders/{id}/assign", syncHandler.AssignFolder)
	protected.HandleFunc("GET /api/folders/{id}/files", syncHandler.ListFiles)
	protected.HandleFunc("POST /api/files/upload", syncHandler.UploadFile)
	protected.HandleFunc("GET /api/files/{id}/download", syncHandler.DownloadFile)
	protected.HandleFunc("DELETE /api/files/{id}", syncHandler.DeleteFile)
	protected.HandleFunc("POST /api/sync", syncHandler.SyncAll)

	mux.Handle("/api/", auth.Middleware(cfg.JWTSecret, protected))

	log.Printf("Server #5 (Golang Sync Service) listening on :%s", cfg.APIPort)
	log.Fatal(http.ListenAndServe(":"+cfg.APIPort, httpx.CORS(mux)))
}
