package gitaly

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"gitlab.com/gitlab-org/gitaly/v19/proto/go/gitalypb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	conn   *grpc.ClientConn
	socket string
	token  string
}

func Dial(socket, tokenFile string) (*Client, error) {
	token, err := os.ReadFile(tokenFile)
	if err != nil {
		return nil, fmt.Errorf("read token: %w", err)
	}
	secret := strings.TrimSpace(string(token))
	if secret == "" {
		return nil, errors.New("token is empty")
	}
	conn, err := grpc.NewClient(
		"unix://"+socket,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(credentialsV2{secret: secret}),
	)
	if err != nil {
		return nil, err
	}
	return &Client{conn: conn, socket: socket, token: secret}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) Check(ctx context.Context) error {
	response, err := gitalypb.NewServerServiceClient(c.conn).ReadinessCheck(ctx, &gitalypb.ReadinessCheckRequest{})
	if err != nil {
		return err
	}
	if failure := response.GetFailureResponse(); failure != nil {
		return fmt.Errorf("gitaly readiness failed: %d checks", len(failure.GetFailedChecks()))
	}
	return nil
}

func (c *Client) Address() string {
	return "unix://" + c.socket
}

func (c *Client) Token() string {
	return c.token
}

func (c *Client) Repository(storageName, relativePath, glRepository, projectPath string) *gitalypb.Repository {
	return &gitalypb.Repository{
		StorageName:   storageName,
		RelativePath:  relativePath,
		GlRepository:  glRepository,
		GlProjectPath: projectPath,
	}
}

func (c *Client) Repositories() gitalypb.RepositoryServiceClient {
	return gitalypb.NewRepositoryServiceClient(c.conn)
}

func (c *Client) Refs() gitalypb.RefServiceClient {
	return gitalypb.NewRefServiceClient(c.conn)
}

func (c *Client) Commits() gitalypb.CommitServiceClient {
	return gitalypb.NewCommitServiceClient(c.conn)
}

func (c *Client) Blobs() gitalypb.BlobServiceClient {
	return gitalypb.NewBlobServiceClient(c.conn)
}

func OperationContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 20*time.Second)
}
