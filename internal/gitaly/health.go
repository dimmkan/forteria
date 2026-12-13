package gitaly

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gitlab.com/gitlab-org/gitaly/v19/proto/go/gitalypb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Checker struct {
	socket    string
	tokenFile string
}

func NewChecker(socket, tokenFile string) *Checker {
	return &Checker{socket: socket, tokenFile: tokenFile}
}

func (c *Checker) Check(ctx context.Context) error {
	token, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return fmt.Errorf("read token: %w", err)
	}
	secret := strings.TrimSpace(string(token))
	if secret == "" {
		return fmt.Errorf("token is empty")
	}
	conn, err := grpc.NewClient(
		"unix://"+c.socket,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(credentialsV2{secret: secret}),
	)
	if err != nil {
		return err
	}
	defer conn.Close()
	response, err := gitalypb.NewServerServiceClient(conn).ReadinessCheck(ctx, &gitalypb.ReadinessCheckRequest{})
	if err != nil {
		return err
	}
	if failure := response.GetFailureResponse(); failure != nil {
		return fmt.Errorf("gitaly readiness failed: %d checks", len(failure.GetFailedChecks()))
	}
	return nil
}

type credentialsV2 struct {
	secret string
}

func (credentialsV2) RequireTransportSecurity() bool { return false }

func (c credentialsV2) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	message := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(c.secret))
	_, _ = mac.Write([]byte(message))
	return map[string]string{
		"authorization": "Bearer v2." + hex.EncodeToString(mac.Sum(nil)) + "." + message,
	}, nil
}
