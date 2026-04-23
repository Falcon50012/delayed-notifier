package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/wb-go/wbf/ginext"
	"github.com/wb-go/wbf/zlog"

	"github.com/Falcon50012/delayed-notifier/internal/cache"
	"github.com/Falcon50012/delayed-notifier/internal/model"
	"github.com/Falcon50012/delayed-notifier/internal/storage"
)

type Handler struct {
	store *storage.Postgres
	cache *cache.Redis
}

func NewHandler(store *storage.Postgres, c *cache.Redis) *Handler {
	return &Handler{store: store, cache: c}
}

func (h *Handler) Router() *ginext.Engine {
	r := ginext.New("")
	r.Use(ginext.Logger(), ginext.Recovery())

	r.GET("/", func(c *ginext.Context) {
		c.File("web/index.html")
	})

	r.POST("/notify", h.createNotification)
	r.GET("/notify/:id", h.getNotification)
	r.DELETE("/notify/:id", h.cancelNotification)
	r.GET("/notifications", h.listNotifications)

	return r
}

func (h *Handler) createNotification(c *ginext.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var req model.CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ginext.H{"error": "invalid JSON: " + err.Error()})
		return
	}
	if err := req.Validate(); err != nil {
		c.JSON(http.StatusUnprocessableEntity, ginext.H{"error": err.Error()})
		return
	}

	now := time.Now().UTC()
	n := &model.Notification{
		ID:          uuid.NewString(),
		Channel:     req.Channel,
		Recipient:   req.Recipient,
		Subject:     req.Subject,
		Message:     req.Message,
		ScheduledAt: req.ScheduledAt.UTC(),
		Status:      model.StatusPending,
		MaxAttempts: req.MaxAttempts,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := h.store.Create(c.Request.Context(), n); err != nil {
		zlog.Logger.Error().Err(err).Msg("[api] create notification")
		c.JSON(http.StatusInternalServerError, ginext.H{"error": "could not create notification"})
		return
	}

	_ = h.cache.Set(c.Request.Context(), n)

	c.JSON(http.StatusCreated, n)
}

func (h *Handler) getNotification(c *ginext.Context) {
	id := c.Param("id")

	if n, err := h.cache.Get(c.Request.Context(), id); err == nil {
		c.JSON(http.StatusOK, n)
		return
	} else if !errors.Is(err, model.ErrNotFound) {
		zlog.Logger.Warn().Err(err).Str("id", id).Msg("[api] cache unavailable, falling back to db")
	}

	n, err := h.store.GetByID(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			c.JSON(http.StatusNotFound, ginext.H{"error": "notification not found"})
			return
		}
		zlog.Logger.Error().Err(err).Str("id", id).Msg("[api] get notification")
		c.JSON(http.StatusInternalServerError, ginext.H{"error": "internal error"})
		return
	}

	_ = h.cache.Set(c.Request.Context(), n)
	c.JSON(http.StatusOK, n)
}

func (h *Handler) cancelNotification(c *ginext.Context) {
	id := c.Param("id")

	n, err := h.store.Cancel(c.Request.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrNotFound):
			c.JSON(http.StatusNotFound, ginext.H{"error": "notification not found"})
		case errors.Is(err, model.ErrAlreadySent):
			c.JSON(http.StatusConflict, ginext.H{"error": "notification already sent"})
		case errors.Is(err, model.ErrAlreadyCancelled):
			c.JSON(http.StatusConflict, ginext.H{"error": "notification already cancelled"})
		case errors.Is(err, model.ErrAlreadyProcessing):
			c.JSON(http.StatusConflict, ginext.H{"error": "notification is already being processed"})
		default:
			zlog.Logger.Error().Err(err).Str("id", id).Msg("[api] cancel notification")
			c.JSON(http.StatusInternalServerError, ginext.H{"error": "internal error"})
		}
		return
	}

	_ = h.cache.Set(c.Request.Context(), n)
	c.JSON(http.StatusOK, n)
}

func (h *Handler) listNotifications(c *ginext.Context) {
	list, err := h.store.List(c.Request.Context())
	if err != nil {
		zlog.Logger.Error().Err(err).Msg("[api] list notifications")
		c.JSON(http.StatusInternalServerError, ginext.H{"error": "internal error"})
		return
	}
	if list == nil {
		list = []*model.Notification{}
	}
	c.JSON(http.StatusOK, list)
}
