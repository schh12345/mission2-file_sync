package config

import (
	"fmt"
	"os"
	"strconv"
)

type StorageNodeConfig struct {
	Name        string
	Mode        string // main | standby | archive
	URL         string
	Host        string
	SSHPort     int
	SSHUser     string
	BasePath    string
	ArchivePath string
	Region      string
}

type Config struct {
	APIPort           string
	DatabaseURL       string
	JWTSecret         string
	StagingDir        string
	SSHPrivateKeyPath string
	AutoSyncSeconds   int
	StorageNodes      []StorageNodeConfig
}

func Load() Config {
	nodes := []StorageNodeConfig{
		{
			Name:     "server2-main",
			Mode:     "main",
			Host:     env("SERVER2_HOST", "server2-main"),
			SSHPort:  envInt("SERVER2_PORT", 22),
			SSHUser:  env("SERVER2_USER", "root"),
			BasePath: env("SERVER2_PATH", "/data/storage"),
			Region:   env("SERVER2_REGION", "SGP1"),
		},
		{
			Name:     "server3-standby",
			Mode:     "standby",
			Host:     env("SERVER3_HOST", "server3-standby"),
			SSHPort:  envInt("SERVER3_PORT", 22),
			SSHUser:  env("SERVER3_USER", "root"),
			BasePath: env("SERVER3_PATH", "/data/storage"),
			Region:   env("SERVER3_REGION", "NYC1"),
		},
		{
			Name:        "server4-archive",
			Mode:        "archive",
			Host:        env("SERVER4_HOST", "server4-archive"),
			SSHPort:     envInt("SERVER4_PORT", 22),
			SSHUser:     env("SERVER4_USER", "root"),
			BasePath:    env("SERVER4_PATH", "/data/storage"),
			ArchivePath: env("SERVER4_ARCHIVE_PATH", "/data/archive"),
			Region:      env("SERVER4_REGION", "FRA1"),
		},
	}
	for i := range nodes {
		nodes[i].URL = fmt.Sprintf("ssh://%s@%s:%d%s", nodes[i].SSHUser, nodes[i].Host, nodes[i].SSHPort, nodes[i].BasePath)
	}

	return Config{
		APIPort:           env("API_PORT", "8080"),
		DatabaseURL:       env("DATABASE_URL", "postgresql://postgres:psql12131415@localhost:5432/filesync"),
		JWTSecret:         env("JWT_SECRET", "mission2-secret"),
		StagingDir:        env("STAGING_DIR", "/tmp/sync-staging"),
		SSHPrivateKeyPath: env("SSH_PRIVATE_KEY_PATH", "/root/.ssh/id_ed25519"),
		AutoSyncSeconds:   envInt("AUTO_SYNC_SECONDS", 3600),
		StorageNodes:      nodes,
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if n, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return n
	}
	return fallback
}
