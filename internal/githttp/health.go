package githttp

import (
	"context"
	"fmt"
	"net"
	"net/http"
)

type Checker struct {
	socket string
	client *http.Client
}

func NewWorkhorseChecker(socket string) *Checker {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}
	return &Checker{socket: socket, client: &http.Client{Transport: transport}}
}

func (c *Checker) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://workhorse/readiness", nil)
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("workhorse readiness status %d", resp.StatusCode)
	}
	return nil
}
