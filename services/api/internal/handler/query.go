package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/google/uuid"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/service"
)

const (
	maxQuestionRunes = 2000
	maxTopK          = 10
)

// QueryHandler answers questions over the user's documents using Server-Sent Events.
type QueryHandler struct {
	querier rag.Querier
	docs    *service.DocumentService
}

// NewQueryHandler builds a QueryHandler.
func NewQueryHandler(q rag.Querier, docs *service.DocumentService) *QueryHandler {
	return &QueryHandler{querier: q, docs: docs}
}

type queryRequest struct {
	Question string `json:"question" binding:"required"`
	TopK     int32  `json:"top_k"`
}

type sourceView struct {
	DocumentID string `json:"document_id"`
	Filename   string `json:"filename"`
	Page       int32  `json:"page"`
	Snippet    string `json:"snippet"`
}

// Query handles POST /api/query. Events: "sources", "token" (many), "done" or "error".
func (h *QueryHandler) Query(c *gin.Context) {
	var req queryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "question is required"})
		return
	}
	req.Question = strings.TrimSpace(req.Question)
	if n := utf8.RuneCountInString(req.Question); n == 0 || n > maxQuestionRunes || req.TopK < 0 || req.TopK > maxTopK {
		c.JSON(http.StatusBadRequest, gin.H{"error": domain.ErrInvalidQuestion.Error()})
		return
	}

	uid := userID(c)
	started := false
	start := func() {
		if started {
			return
		}
		started = true
		hd := c.Writer.Header()
		hd.Set("Content-Type", "text/event-stream")
		hd.Set("Cache-Control", "no-cache")
		hd.Set("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
	}
	send := func(event string, payload any) error {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, data); err != nil {
			return err
		}
		c.Writer.Flush()
		return nil
	}

	err := h.querier.Query(c.Request.Context(), uid.String(), req.Question, req.TopK, func(ch rag.Chunk) error {
		start()
		if len(ch.Sources) > 0 {
			return send("sources", h.sourceViews(c, uid, ch.Sources))
		}
		return send("token", gin.H{"text": ch.Text})
	})
	if err != nil {
		if !started {
			writeQueryError(c, err) // nothing sent yet: use a proper HTTP status
			return
		}
		_ = send("error", gin.H{"error": "the answer was interrupted"})
		return
	}
	start()
	_ = send("done", gin.H{})
}

// sourceViews enriches sources with filenames, only for documents the user owns.
func (h *QueryHandler) sourceViews(c *gin.Context, uid uuid.UUID, sources []rag.Source) []sourceView {
	names := map[string]string{}
	views := make([]sourceView, 0, len(sources))
	for _, s := range sources {
		name, ok := names[s.DocumentID]
		if !ok {
			if id, err := uuid.Parse(s.DocumentID); err == nil {
				if doc, err := h.docs.Get(c.Request.Context(), uid, id); err == nil {
					name = doc.Filename
				}
			}
			names[s.DocumentID] = name
		}
		views = append(views, sourceView{DocumentID: s.DocumentID, Filename: name, Page: s.Page, Snippet: s.Snippet})
	}
	return views
}

func writeQueryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidQuestion):
		c.JSON(http.StatusBadRequest, gin.H{"error": domain.ErrInvalidQuestion.Error()})
	case errors.Is(err, domain.ErrRagUnavailable):
		c.JSON(http.StatusBadGateway, gin.H{"error": domain.ErrRagUnavailable.Error()})
	default:
		writeError(c, err)
	}
}
