package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"shortener/internal/model"
	"shortener/internal/service"
)

type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func NewRouter(h *Handler) http.Handler {
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/health", h.Health)
	r.GET("/:code", h.Redirect)

	api := r.Group("/api/links")
	{
		api.POST("", h.CreateLink)
		api.GET("/:code/stats", h.GetStats)
		api.DELETE("/:code", h.DeleteLink)
	}

	return r
}

func (h *Handler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) CreateLink(c *gin.Context) {
	var req model.CreateLinkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	link, err := h.svc.CreateLink(c.Request.Context(), &req)
	if err != nil {
		if errors.Is(err, service.ErrCodeTaken) {
			c.JSON(http.StatusConflict, gin.H{"error": "short code already taken"})
			return
		}
		log.Printf("[handler] ERROR create link: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create link"})
		return
	}

	c.JSON(http.StatusCreated, link)
}

func (h *Handler) Redirect(c *gin.Context) {
	code := c.Param("code")

	url, err := h.svc.ResolveLink(c.Request.Context(), code)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "link not found"})
			return
		}
		if errors.Is(err, service.ErrExpired) {
			c.JSON(http.StatusGone, gin.H{"error": "link has expired"})
			return
		}
		log.Printf("[handler] ERROR resolve %s: %v", code, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	h.svc.RecordClick(code, c.ClientIP(), c.Request.UserAgent())
	c.Redirect(http.StatusFound, url)
}

func (h *Handler) GetStats(c *gin.Context) {
	code := c.Param("code")

	stats, err := h.svc.GetStats(c.Request.Context(), code)
	if err != nil {
		if errors.Is(err, service.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "link not found"})
			return
		}
		log.Printf("[handler] ERROR get stats %s: %v", code, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.JSON(http.StatusOK, stats)
}

func (h *Handler) DeleteLink(c *gin.Context) {
	code := c.Param("code")

	if err := h.svc.DeleteLink(c.Request.Context(), code); err != nil {
		if errors.Is(err, service.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "link not found"})
			return
		}
		log.Printf("[handler] ERROR delete link %s: %v", code, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.Status(http.StatusNoContent)
}
