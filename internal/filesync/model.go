package filesync

import "time"

type ServerNode struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Mode        string    `json:"mode"` // main | standby | archive
	URL         string    `json:"url"`
	Host        string    `json:"host"`
	SSHPort     int       `json:"ssh_port"`
	SSHUser     string    `json:"ssh_user"`
	BasePath    string    `json:"base_path"`
	ArchivePath string    `json:"archive_path"`
	Region      string    `json:"region"`
	Status      string    `json:"status"`
	LastSyncAt  time.Time `json:"last_sync_at"`
}

type Folder struct {
	ID            int       `json:"id"`
	Name          string    `json:"name"`
	Path          string    `json:"path"`
	OwnerName     string    `json:"owner_name"`
	Department    string    `json:"department"`
	AssignedUsers []string  `json:"assigned_users"`
	CreatedAt     time.Time `json:"created_at"`
}

type FileItem struct {
	ID           int       `json:"id"`
	FolderID     int       `json:"folder_id"`
	Name         string    `json:"name"`
	RelativePath string    `json:"relative_path"`
	SizeBytes    int64     `json:"size_bytes"`
	Version      int       `json:"version"`
	IsDeleted    bool      `json:"is_deleted"`
	UploadedBy   string    `json:"uploaded_by"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type NodeFileEntry struct {
	Path      string `json:"path"`
	IsDir     bool   `json:"is_dir"`
	SizeBytes int64  `json:"size_bytes"`
}

type NodeStatus struct {
	Name    string          `json:"name"`
	Mode    string          `json:"mode"`
	Region  string          `json:"region"`
	Online  bool            `json:"online"`
	Error   string          `json:"error,omitempty"`
	Files   []NodeFileEntry `json:"files"`
	Archive []NodeFileEntry `json:"archive,omitempty"`
}

type SyncStep struct {
	Server  string `json:"server"`
	Mode    string `json:"mode"`
	Status  string `json:"status"`
	Command string `json:"command"`
	Output  string `json:"output"`
}
