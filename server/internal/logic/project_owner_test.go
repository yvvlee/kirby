package logic

import (
	"context"
	"errors"
	"testing"

	"github.com/yvvlee/kirby/server/internal/permission"
	"github.com/yvvlee/kirby/server/internal/repository/mock_repository"
)

func TestProjectOwnerRequirement(t *testing.T) {
	for _, role := range []string{"MAINTAINER", "MEMBER", "GUEST", "UNKNOWN"} {
		t.Run(role, func(t *testing.T) {
			container1 := wireTestContainer(t)

			(&memberRejectRepoFixture{
				actor: role,
			}).configure(t, container1.ProjectLogic.members.(*mock_repository.MockProjectMemberRepository))
			l := container1.ProjectLogic

			if err := l.requireOwner(context.Background(), 7, 1); !errors.Is(err, permission.ErrForbidden) {
				t.Fatalf("expected forbidden for %s, got %v", role, err)
			}
		})
	}
	container2 := wireTestContainer(t)

	(&memberRejectRepoFixture{
		actor: "OWNER",
	}).configure(t, container2.ProjectLogic.members.(*mock_repository.MockProjectMemberRepository))
	l := container2.ProjectLogic

	if err := l.requireOwner(context.Background(), 7, 1); err != nil {
		t.Fatal(err)
	}
	if err := l.requireOwner(context.Background(), 7, 2); err == nil {
		t.Fatal("cross-project owner accepted")
	}
}
