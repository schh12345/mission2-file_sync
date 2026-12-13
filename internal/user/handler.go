package user

import (
	"encoding/json"
	"net/http"

	"github.com/schh12345/mission2-file_sync/internal/auth"
	"github.com/schh12345/mission2-file_sync/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid json")
		return
	}
	token, u, err := h.svc.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"token": token, "user": u})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	c := auth.CurrentUser(r)
	httpx.JSON(w, http.StatusOK, User{
		ID:         c.UserID,
		Username:   c.Username,
		Role:       c.Role,
		Department: c.Department,
	})
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	if auth.CurrentUser(r).Role != "admin" {
		httpx.Error(w, http.StatusForbidden, "admin only")
		return
	}
	users, err := h.svc.ListUsers(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, users)
}
