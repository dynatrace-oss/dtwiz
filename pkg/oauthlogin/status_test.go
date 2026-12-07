package oauthlogin_test

import (
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/oauthlogin"
)

func TestList_NoConfig_ReturnsEmpty(t *testing.T) {
	// Arrange
	isolate(t)

	// Act
	sessions, err := oauthlogin.List()

	// Assert
	if err != nil || len(sessions) != 0 {
		t.Errorf("List = %v, %v; want empty", sessions, err)
	}
}

func TestList_ReturnsSessionsInLoginOrder(t *testing.T) {
	// Arrange
	isolate(t)
	client := (&fakeAuth{}).client()
	login(t, client, testEnv)
	login(t, client, otherEnv)

	// Act
	sessions, err := oauthlogin.List()

	// Assert
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != 2 || sessions[0].Environment != testEnv || sessions[1].Environment != otherEnv {
		t.Errorf("unexpected sessions %+v", sessions)
	}
	if sessions[0].LoggedInAt.IsZero() || len(sessions[0].Scopes) == 0 {
		t.Errorf("session lacks login time or scopes: %+v", sessions[0])
	}
}
