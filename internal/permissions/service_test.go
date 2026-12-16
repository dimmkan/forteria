package permissions

import (
	"context"
	"errors"
	"testing"

	"forteria.dev/forteria/internal/auth"
	"forteria.dev/forteria/internal/projects"
)

func TestProjectMetadataVisibility(t *testing.T) {
	service := &Service{}
	actor := &auth.Actor{Browser: true, UserID: 1}
	tests := []struct {
		name       string
		visibility string
		actor      *auth.Actor
		want       error
	}{
		{name: "anonymous public", visibility: "public"},
		{name: "anonymous internal", visibility: "internal", want: ErrUnauthenticated},
		{name: "anonymous private", visibility: "private", want: ErrUnauthenticated},
		{name: "authenticated public", visibility: "public", actor: actor},
		{name: "authenticated internal", visibility: "internal", actor: actor},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := service.AuthorizeProjectMetadata(context.Background(), test.actor, projects.Project{Visibility: test.visibility})
			if !errors.Is(err, test.want) {
				t.Fatalf("unexpected error: %v, want %v", err, test.want)
			}
		})
	}
}
