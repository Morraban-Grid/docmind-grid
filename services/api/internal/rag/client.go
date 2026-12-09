// Package rag is the gRPC client for the Python RAG service.
package rag

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/Morraban-Grid/docmind-grid/services/api/internal/domain"
	"github.com/Morraban-Grid/docmind-grid/services/api/internal/rag/pb"
)

// Indexer indexes and removes documents in the RAG service.
type Indexer interface {
	IndexDocument(ctx context.Context, doc *domain.Document) error
	DeleteDocument(ctx context.Context, userID, documentID string) error
}

// Client is the gRPC implementation of Indexer.
type Client struct {
	conn *grpc.ClientConn
	rpc  pb.RagServiceClient
}

// NewClient creates a lazy connection. The RAG service is only reachable inside the
// private Docker network, so transport credentials are insecure by design.
func NewClient(addr string) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, rpc: pb.NewRagServiceClient(conn)}, nil
}

// Close releases the connection.
func (c *Client) Close() error { return c.conn.Close() }

// IndexDocument asks the RAG service to index an uploaded document.
func (c *Client) IndexDocument(ctx context.Context, doc *domain.Document) error {
	_, err := c.rpc.IndexDocument(ctx, &pb.IndexDocumentRequest{
		DocumentId:  doc.ID.String(),
		UserId:      doc.UserID.String(),
		ObjectKey:   doc.ObjectKey,
		ContentType: doc.ContentType,
	})
	return mapError(err)
}

// DeleteDocument removes a document's chunks from the vector index.
func (c *Client) DeleteDocument(ctx context.Context, userID, documentID string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := c.rpc.DeleteDocument(ctx, &pb.DeleteDocumentRequest{DocumentId: documentID, UserId: userID})
	return mapError(err)
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	switch status.Code(err) {
	case codes.FailedPrecondition:
		return domain.ErrNoExtractableText
	case codes.Unavailable, codes.DeadlineExceeded:
		return errors.Join(domain.ErrRagUnavailable, err)
	default:
		return err
	}
}
