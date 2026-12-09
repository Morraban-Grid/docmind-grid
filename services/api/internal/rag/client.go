// Package rag is the gRPC client for the Python RAG service.
package rag

import (
	"context"
	"errors"
	"io"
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

// Source is a document excerpt used to ground an answer.
type Source struct {
	DocumentID string
	Page       int32
	Snippet    string
}

// Chunk is one streamed piece of an answer: sources (sent first) or text.
type Chunk struct {
	Text    string
	Sources []Source
}

// Querier answers questions over a user's documents.
type Querier interface {
	// Query streams chunks to emit until the answer completes or emit returns an error.
	Query(ctx context.Context, userID, question string, topK int32, emit func(Chunk) error) error
}

// Client is the gRPC implementation of Indexer.
type Client struct {
	conn *grpc.ClientConn
	rpc  pb.RagServiceClient
}

// tokenAuth attaches the shared internal token to every call.
type tokenAuth struct{ token string }

func (t tokenAuth) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{"x-internal-token": t.token}, nil
}

// RequireTransportSecurity is false because the link stays inside the private network.
func (tokenAuth) RequireTransportSecurity() bool { return false }

// NewClient creates a lazy connection. The RAG service is only reachable from the private
// network and every call carries a shared secret, so plaintext transport is acceptable here.
func NewClient(addr, internalToken string) (*Client, error) {
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(tokenAuth{token: internalToken}))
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

// Query streams an answer for the question, scoped to the user's documents.
func (c *Client) Query(ctx context.Context, userID, question string, topK int32, emit func(Chunk) error) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	stream, err := c.rpc.Query(ctx, &pb.QueryRequest{UserId: userID, Question: question, TopK: topK})
	if err != nil {
		return mapError(err)
	}
	for {
		msg, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return mapError(err)
		}
		chunk := Chunk{Text: msg.GetText()}
		for _, s := range msg.GetSources() {
			chunk.Sources = append(chunk.Sources, Source{DocumentID: s.GetDocumentId(), Page: s.GetPage(), Snippet: s.GetSnippet()})
		}
		if err := emit(chunk); err != nil {
			return err
		}
	}
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	switch status.Code(err) {
	case codes.FailedPrecondition:
		return domain.ErrNoExtractableText
	case codes.Unauthenticated:
		return errors.Join(domain.ErrRagUnavailable, err) // misconfigured token: treat as unavailable
	case codes.InvalidArgument:
		return domain.ErrInvalidQuestion
	case codes.Unavailable, codes.DeadlineExceeded:
		return errors.Join(domain.ErrRagUnavailable, err)
	default:
		return err
	}
}
