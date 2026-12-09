package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/middleware"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
)

// DocumentHandler exposes document endpoints.
type DocumentHandler struct {
	svc     *service.DocumentService
	maxSize int64
}

// NewDocumentHandler builds a DocumentHandler.
func NewDocumentHandler(svc *service.DocumentService, maxSize int64) *DocumentHandler {
	return &DocumentHandler{svc: svc, maxSize: maxSize}
}

func userID(c *gin.Context) uuid.UUID {
	id, _ := c.MustGet(middleware.UserIDKey).(uuid.UUID)
	return id
}

// Upload handles POST /api/documents (multipart field "file").
func (h *DocumentHandler) Upload(c *gin.Context) {
	// Reject oversized bodies early; allow a little overhead for multipart framing.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxSize+1<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": domain.ErrFileTooLarge.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "multipart field \"file\" is required"})
		return
	}
	f, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot read file"})
		return
	}
	defer f.Close()

	doc, err := h.svc.Upload(c.Request.Context(), userID(c), fh.Filename, f)
	if err != nil {
		writeDocError(c, err)
		return
	}
	c.JSON(http.StatusCreated, doc)
}

// List handles GET /api/documents.
func (h *DocumentHandler) List(c *gin.Context) {
	docs, err := h.svc.List(c.Request.Context(), userID(c))
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, docs)
}

// Get handles GET /api/documents/:id.
func (h *DocumentHandler) Get(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	doc, err := h.svc.Get(c.Request.Context(), userID(c), id)
	if err != nil {
		writeDocError(c, err)
		return
	}
	c.JSON(http.StatusOK, doc)
}

// Delete handles DELETE /api/documents/:id.
func (h *DocumentHandler) Delete(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), userID(c), id); err != nil {
		writeDocError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Reindex handles POST /api/documents/:id/reindex.
func (h *DocumentHandler) Reindex(c *gin.Context) {
	id, ok := parseID(c)
	if !ok {
		return
	}
	doc, err := h.svc.Reindex(c.Request.Context(), userID(c), id)
	if err != nil {
		writeDocError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, doc)
}

func parseID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid document id"})
		return uuid.Nil, false
	}
	return id, true
}

func writeDocError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrDocumentNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrFileTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrUnsupportedFileType):
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrRagUnavailable):
		c.JSON(http.StatusBadGateway, gin.H{"error": domain.ErrRagUnavailable.Error()})
	case errors.Is(err, domain.ErrNotReindexable):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, domain.ErrEmptyFile):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		writeError(c, err)
	}
}
