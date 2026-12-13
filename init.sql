-- Server #6: Simplified Database Schema (5 Tables)
-- Stores server URLs, folder/file metadata, and user/department permissions.

CREATE TABLE IF NOT EXISTS servers (
    id SERIAL PRIMARY KEY,
    name VARCHAR(50) UNIQUE NOT NULL,       -- server2-main, server3-standby, server4-archive
    mode VARCHAR(20) NOT NULL,              -- main | standby | archive
    url VARCHAR(255) NOT NULL,              -- e.g. ssh://root@server2-main:22/data/storage
    host VARCHAR(255) NOT NULL,
    ssh_port INTEGER NOT NULL DEFAULT 22,
    ssh_user VARCHAR(100) NOT NULL DEFAULT 'root',
    base_path VARCHAR(255) NOT NULL DEFAULT '/data/storage',
    archive_path VARCHAR(255) DEFAULT '',
    region VARCHAR(50) NOT NULL DEFAULT 'SGP1',
    status VARCHAR(30) NOT NULL DEFAULT 'online',
    last_sync_at TIMESTAMP DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS users (
    id SERIAL PRIMARY KEY,
    username VARCHAR(100) UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role VARCHAR(20) NOT NULL CHECK (role IN ('admin', 'user')),
    department VARCHAR(100) NOT NULL DEFAULT 'General'
);

CREATE TABLE IF NOT EXISTS folders (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    path VARCHAR(500) UNIQUE NOT NULL,
    owner_name VARCHAR(100) NOT NULL,
    department VARCHAR(100) DEFAULT '',       -- department assigned to this folder (optional)
    created_at TIMESTAMP DEFAULT NOW()
);

-- Link table (Many-to-Many) assigning normal users to folders
CREATE TABLE IF NOT EXISTS user_folders (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    folder_id INTEGER NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, folder_id)
);

CREATE TABLE IF NOT EXISTS files (
    id SERIAL PRIMARY KEY,
    folder_id INTEGER NOT NULL REFERENCES folders(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    relative_path VARCHAR(600) UNIQUE NOT NULL,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    version INTEGER NOT NULL DEFAULT 1,
    is_deleted BOOLEAN NOT NULL DEFAULT FALSE,
    uploaded_by VARCHAR(100) NOT NULL,
    updated_at TIMESTAMP DEFAULT NOW()
);
