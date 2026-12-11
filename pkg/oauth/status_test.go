package oauth

import (
	"context"
	"errors"
	"testing"
)

func TestList_NoConfig_ReturnsEmpty(t *testing.T) {
	// Arrange
	isolate(t)

	// Act
	sessions, err := ListSessions()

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
	sessions, err := ListSessions()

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

func TestHasSession(t *testing.T) {
	// Arrange
	isolate(t)
	login(t, (&fakeAuth{}).client(), testEnv)

	// Act
	loggedIn, other := HasSession(testEnv), HasSession(otherEnv)

	// Assert
	if !loggedIn || other {
		t.Errorf("HasSession = %v for the login, %v for another environment; want true, false", loggedIn, other)
	}
}

func TestStoredPlatformToken_ReturnsTokenWithoutCalls(t *testing.T) {
	// Arrange
	isolate(t)
	iam := &fakeIAM{}
	created, err := provisionClient(t, &fakeAuth{}, iam).PlatformToken(context.Background(), testEnv)
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	calls := len(iam.users) + len(iam.tokens)

	// Act
	got, err := StoredPlatformToken(testEnv)

	// Assert
	if err != nil {
		t.Fatalf("StoredPlatformToken: %v", err)
	}
	if got.Token != created.Token || got.ServiceUser != fakeUser || got.ServiceUserName != created.ServiceUserName || got.Created {
		t.Errorf("got %+v, want the stored token of %s", got, fakeUser)
	}
	if len(iam.users)+len(iam.tokens) != calls {
		t.Error("StoredPlatformToken called the IAM API")
	}
}

func TestStoredPlatformToken_NoToken_ReturnsNoSession(t *testing.T) {
	// Arrange
	isolate(t)
	login(t, (&fakeAuth{}).client(), testEnv)

	// Act
	_, loggedIn := StoredPlatformToken(testEnv)
	_, other := StoredPlatformToken(otherEnv)

	// Assert
	if !errors.Is(loggedIn, ErrNoSession) || !errors.Is(other, ErrNoSession) {
		t.Errorf("errors = %v, %v; want ErrNoSession for both", loggedIn, other)
	}
}
