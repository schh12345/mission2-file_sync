package db

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/schh12345/mission2-file_sync/internal/config"
	"golang.org/x/crypto/bcrypt"
)

func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	var pool *pgxpool.Pool
	var err error
	for range 15 {
		pool, err = pgxpool.New(ctx, databaseURL)
		if err == nil && pool.Ping(ctx) == nil {
			return pool, nil
		}
		if pool != nil {
			pool.Close()
		}
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("database connect failed: %w", err)
}

// Seed users (admin, sok, bob).
func Seed(ctx context.Context, pool *pgxpool.Pool, nodes []config.StorageNodeConfig) error {
	demoUsers := []struct {
		username, password, role, dept string
	}{
		{
			env("ADMIN_NAME", "admin"), 
			env("ADMIN_PASSWORD", "admin123"),
			"admin", 
			env("ADMIN_DEPARTMENT", "IT"),
		},
		{
			env("USER1", "sok"), 
			env("USER1_PASSWORD", "sok123"),
			"user", 
			env("USER1_DEPARTMENT", "Marketing"),
		},
		{
			env("USER2", "bob"), 
			env("USER2_PASSWORD", "bob123"),
			"user", 
			env("USER2_DEPARTMENT", "HR"),
		},
		
	}
	for _, u := range demoUsers {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.password), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		_, err = pool.Exec(ctx, `
			INSERT INTO users (username, password_hash, role, department)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (username) DO NOTHING
		`, u.username, string(hash), u.role, u.dept)
		if err != nil {
			return err
		}
	}

	for _, n := range nodes {
		_, err := pool.Exec(ctx, `
			INSERT INTO servers (name, mode, url, host, ssh_port, ssh_user, base_path, archive_path, region, status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'online')
			ON CONFLICT (name) DO UPDATE SET
				mode=EXCLUDED.mode, url=EXCLUDED.url, host=EXCLUDED.host,
				ssh_port=EXCLUDED.ssh_port, ssh_user=EXCLUDED.ssh_user,
				base_path=EXCLUDED.base_path, archive_path=EXCLUDED.archive_path, region=EXCLUDED.region
		`, n.Name, n.Mode, n.URL, n.Host, n.SSHPort, n.SSHUser, n.BasePath, n.ArchivePath, n.Region)
		if err != nil {
			return err
		}
	}
	return nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

