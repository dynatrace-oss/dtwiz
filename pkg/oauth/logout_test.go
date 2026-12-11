package oauth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

const otherEnv = "https://xyz98765.apps.dynatrace.com"

func login(t *testing.T, client *Client, env string) {
	t.Helper()
	if _, err := client.Login(context.Background(), env); err != nil {
		t.Fatalf("Login %s: %v", env, err)
	}
}

func deleteKeyringToken(t *testing.T, host string) {
	t.Helper()
	if err := keyring.Delete("dtwiz", host); err != nil {
		t.Fatalf("delete keyring entry: %v", err)
	}
}

func TestLogout_RemovesTokenAndSession(t *testing.T) {
	// Arrange
	dir := isolate(t)
	client := (&fakeAuth{}).client()
	login(t, client, testEnv)
	login(t, client, otherEnv)

	// Act
	s, err := client.Logout(testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if s.Environment != testEnv {
		t.Errorf("logged out of %q, want %q", s.Environment, testEnv)
	}
	if _, ok := storedRefreshToken(t, "abc12345.apps.dynatrace.com"); ok {
		t.Error("refresh token still stored")
	}
	if _, ok := storedRefreshToken(t, "xyz98765.apps.dynatrace.com"); !ok {
		t.Error("the other environment's token was removed")
	}
	if sessions := readIndex(t, dir); len(sessions) != 1 || sessions[0]["environment"] != otherEnv {
		t.Errorf("unexpected auth config %v", sessions)
	}
}

func TestLogout_NoEnvironment_OneSession_RemovesIt(t *testing.T) {
	// Arrange
	isolate(t)
	client := (&fakeAuth{}).client()
	login(t, client, testEnv)

	// Act
	s, err := client.Logout("")

	// Assert
	if err != nil || s.Environment != testEnv {
		t.Errorf("Logout = %+v, %v; want %s", s, err, testEnv)
	}
}

func TestLogout_NoEnvironment_SeveralSessions_AsksForOne(t *testing.T) {
	// Arrange
	dir := isolate(t)
	client := (&fakeAuth{}).client()
	login(t, client, testEnv)
	login(t, client, otherEnv)

	// Act
	_, err := client.Logout("")

	// Assert
	if err == nil || !strings.Contains(err.Error(), "--environment") {
		t.Errorf("err = %v, want a hint naming --environment", err)
	}
	for _, environment := range []string{"abc12345.apps.dynatrace.com", "xyz98765.apps.dynatrace.com"} {
		if _, ok := storedRefreshToken(t, environment); !ok {
			t.Errorf("token for %s was removed", environment)
		}
	}
	if sessions := readIndex(t, dir); len(sessions) != 2 {
		t.Errorf("sessions changed: %v", sessions)
	}
}

func TestLogout_NotLoggedIn_ReturnsErrNoSession(t *testing.T) {
	for _, env := range []string{"", testEnv} {
		t.Run(env, func(t *testing.T) {
			// Arrange
			isolate(t)
			client := (&fakeAuth{}).client()

			// Act
			_, err := client.Logout(env)

			// Assert
			if !errors.Is(err, ErrNoSession) {
				t.Errorf("err = %v, want ErrNoSession", err)
			}
		})
	}
}

func TestLogout_TokenAlreadyGone_StillRemovesSession(t *testing.T) {
	// Arrange
	dir := isolate(t)
	client := (&fakeAuth{}).client()
	login(t, client, testEnv)
	deleteKeyringToken(t, "abc12345.apps.dynatrace.com")

	// Act
	_, err := client.Logout(testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if sessions := readIndex(t, dir); len(sessions) != 0 {
		t.Errorf("session still listed: %v", sessions)
	}
}

func TestLogout_RemovesPlatformToken(t *testing.T) {
	// Arrange
	isolate(t)
	client := provisionClient(t, &fakeAuth{}, &fakeIAM{})
	if _, err := client.PlatformToken(context.Background(), testEnv); err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}

	// Act
	s, err := client.Logout(testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := keyring.Get("dtwiz", testHost+".platform-token"); err == nil {
		t.Error("platform token still stored")
	}
	if s.ServiceUser != fakeUser {
		t.Errorf("logout reports service user %q, want %q", s.ServiceUser, fakeUser)
	}
}
