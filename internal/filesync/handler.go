package filesync

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/schh12345/mission2-file_sync/internal/auth"
	"github.com/schh12345/mission2-file_sync/internal/httpx"
)

type Handler struct {
	repo *Repo
	svc  *Service
}

func NewHandler(repo *Repo, svc *Service) *Handler {
	return &Handler{repo: repo, svc: svc}
}

func (h *Handler) ListServers(w http.ResponseWriter, r *http.Request) {
	list, err := h.repo.ListServers(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, list)
}

func (h *Handler) InspectServers(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, h.svc.InspectAll(r.Context()))
}

func (h *Handler) ListFolders(w http.ResponseWriter, r *http.Request) {
	folders, err := h.repo.ListFoldersForUser(r.Context(), auth.CurrentUser(r))
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	if folders == nil {
		folders = []Folder{}
	}
	httpx.JSON(w, http.StatusOK, folders)
}

func (h *Handler) CreateFolder(w http.ResponseWriter, r *http.Request) {
	u := auth.CurrentUser(r)
	if u.Role != "admin" {
		httpx.Error(w, http.StatusForbidden, "only admin can create folders")
		return
	}
	var req struct {
		Name       string `json:"name"`
		Department string `json:"department"`
		UserIDs    []int  `json:"user_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid json")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || strings.ContainsAny(name, `/\`) {
		httpx.Error(w, http.StatusBadRequest, "invalid folder name")
		return
	}

	steps, err := h.svc.CreateFolder(r.Context(), name)
	h.logSteps(r.Context(), "create_folder", steps)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	folder, err := h.repo.CreateFolder(r.Context(), name, name, u.Username, req.Department, req.UserIDs)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"folder": folder, "steps": steps})
}

func (h *Handler) AssignFolder(w http.ResponseWriter, r *http.Request) {
	if auth.CurrentUser(r).Role != "admin" {
		httpx.Error(w, http.StatusForbidden, "admin only")
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid folder id")
		return
	}
	var req struct {
		Department string `json:"department"`
		UserIDs    []int  `json:"user_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := h.repo.UpdateFolderAssignment(r.Context(), id, req.Department, req.UserIDs); err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (h *Handler) ListFiles(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid folder id")
		return
	}
	folder, err := h.repo.GetFolder(r.Context(), id)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "folder not found")
		return
	}
	if !h.repo.CanAccessFolder(r.Context(), auth.CurrentUser(r), folder) {
		httpx.Error(w, http.StatusForbidden, "access denied")
		return
	}
	files, err := h.repo.ListFiles(r.Context(), id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	if files == nil {
		files = []FileItem{}
	}
	httpx.JSON(w, http.StatusOK, files)
}

func (h *Handler) UploadFile(w http.ResponseWriter, r *http.Request) {
	u := auth.CurrentUser(r)
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid multipart upload")
		return
	}
	folderID, err := strconv.Atoi(r.FormValue("folder_id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "folder_id required")
		return
	}
	folder, err := h.repo.GetFolder(r.Context(), folderID)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "folder not found")
		return
	}
	if !h.repo.CanAccessFolder(r.Context(), u, folder) {
		httpx.Error(w, http.StatusForbidden, "access denied")
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "file required")
		return
	}
	defer file.Close()

	base := filepath.Base(hdr.Filename)
	relPath := path.Join(folder.Path, base)
	size, steps, err := h.svc.UploadFile(r.Context(), relPath, file)
	h.logSteps(r.Context(), "upload", steps)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	saved, err := h.repo.SaveFile(r.Context(), folderID, base, relPath, size, u.Username)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"file": saved, "steps": steps})
}

func (h *Handler) DownloadFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid file id")
		return
	}
	f, err := h.repo.GetFile(r.Context(), id)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "file not found")
		return
	}
	folder, err := h.repo.GetFolder(r.Context(), f.FolderID)
	if err != nil || !h.repo.CanAccessFolder(r.Context(), auth.CurrentUser(r), folder) {
		httpx.Error(w, http.StatusForbidden, "access denied")
		return
	}
	tmpPath, err := h.svc.FetchFromMain(r.Context(), f.RelativePath)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	defer os.Remove(tmpPath)
	w.Header().Set("Content-Disposition", `attachment; filename="`+f.Name+`"`)
	http.ServeFile(w, r, tmpPath)
}

func (h *Handler) DeleteFile(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid file id")
		return
	}
	f, err := h.repo.GetFile(r.Context(), id)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "file not found")
		return
	}
	folder, err := h.repo.GetFolder(r.Context(), f.FolderID)
	if err != nil || !h.repo.CanAccessFolder(r.Context(), auth.CurrentUser(r), folder) {
		httpx.Error(w, http.StatusForbidden, "access denied")
		return
	}
	steps, err := h.svc.DeleteFile(r.Context(), f.RelativePath)
	h.logSteps(r.Context(), "delete", steps)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	if err := h.repo.MarkFileDeleted(r.Context(), id); err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"message": "Removed from Server #2 (Main) and #3 (Standby); kept on Server #4 (Archive)",
		"steps":   steps,
	})
}

func (h *Handler) SyncAll(w http.ResponseWriter, r *http.Request) {
	steps, err := h.svc.SyncAll(r.Context())
	h.logSteps(r.Context(), "sync", steps)
	if err != nil {
		httpx.JSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "steps": steps})
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"message": "All 3 storage servers synchronized", "steps": steps})
}

func (h *Handler) logSteps(ctx context.Context, action string, steps []SyncStep) {
	for _, st := range steps {
		h.repo.UpdateServerStatus(ctx, st.Server, st.Status)
		log.Printf("[%s] server=%s status=%s cmd=%s", action, st.Server, st.Status, st.Command)
	}
}
