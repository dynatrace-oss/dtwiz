package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	testHost       = "abc12345.apps.dynatrace.com"
	prodPolicy     = "b803f44e-6241-4364-a705-8bc906a439d6"
	fakeUser       = "11111111-1111-1111-1111-111111111111"
	fakeGroup      = "22222222-2222-2222-2222-222222222222"
	fakeTokenValue = "dt0s16.FAKE.secret"
	newUser        = "33333333-3333-3333-3333-333333333333"
	newGroup       = "44444444-4444-4444-4444-444444444444"
)

// fakeIAM serves the tenant's reserved IAM API and records the calls.
type fakeIAM struct {
	mu sync.Mutex
	// forbid answers every call with 403; bound answers bindings with
	// "binding already exists".
	forbid bool
	bound  bool
	// deleted means an admin deleted fakeUser: calls naming it or its group
	// get 404, and new service users get newUser.
	deleted bool
	// missing answers every binding with 404.
	missing bool

	users, bindings, tokens []map[string]any
	bindPaths               []string
	auth                    []string
}

func (f *fakeIAM) start(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return srv.URL
}

func (f *fakeIAM) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	w.Header().Set("Content-Type", "application/json")
	if f.forbid {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Permission denied"}}`))
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/platform-reserved/iam/v2")
	switch {
	case r.Method == http.MethodPost && path == "/service-users":
		f.users = append(f.users, body)
		user, group := fakeUser, fakeGroup
		if f.deleted {
			user, group = newUser, newGroup
		}
		_, _ = w.Write([]byte(`{"uuid":"` + user + `","groupUuid":"` + group + `"}`))
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/bindings/"):
		f.bindings = append(f.bindings, body)
		f.bindPaths = append(f.bindPaths, path)
		if f.missing || f.deleted && slices.Contains(anyStrings(body["groups"]), fakeGroup) {
			notFound(w, fakeGroup)
			return
		}
		if f.bound {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":400,"message":"such binding already exists"}}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && path == "/platform-token":
		f.tokens = append(f.tokens, body)
		if f.deleted && body["userUuid"] == fakeUser {
			notFound(w, fakeUser)
			return
		}
		_, _ = w.Write([]byte(`{"tokenId":"dt0s16.FAKE","token":"` + fakeTokenValue + `"}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// notFound answers like the IAM API does for a deleted service user.
func notFound(w http.ResponseWriter, uid string) {
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`{"error":{"code":404,"message":"Could not find user with uid ` + uid + `"}}`))
}

// anyStrings returns the strings in a decoded JSON array.
func anyStrings(v any) []string {
	var out []string
	items, _ := v.([]any)
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// provisionClient logs in to testEnv and returns a client whose IAM calls go
// to iam.
func provisionClient(t *testing.T, auth *fakeAuth, iam *fakeIAM) *Client {
	t.Helper()
	client := auth.client().WithAPI(iam.start(t))
	login(t, client, testEnv)
	return client
}

// setTokenVersion rewrites the stored token's scope-list version, as an
// older dtwiz would have left it.
func setTokenVersion(t *testing.T, dir string, version int) {
	t.Helper()
	path := filepath.Join(dir, "auth.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read auth config: %v", err)
	}
	var ix map[string][]map[string]any
	if err := json.Unmarshal(data, &ix); err != nil {
		t.Fatalf("parse auth config: %v", err)
	}
	ix["sessions"][0]["token_version"] = version
	data, _ = json.Marshal(ix)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write auth config: %v", err)
	}
}

func TestPlatformToken_FirstUse_CreatesServiceUserBindingAndToken(t *testing.T) {
	// Arrange
	dir := isolate(t)
	iam := &fakeIAM{}
	client := provisionClient(t, &fakeAuth{}, iam)

	// Act
	got, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	if got.Token != fakeTokenValue || got.ServiceUser != fakeUser || !got.Created {
		t.Errorf("got service user %q, created %v; want %q, created", got.ServiceUser, got.Created, fakeUser)
	}
	if len(iam.users) != 1 || len(iam.bindings) != 1 || len(iam.tokens) != 1 {
		t.Fatalf("calls: %d service users, %d bindings, %d tokens; want 1 each", len(iam.users), len(iam.bindings), len(iam.tokens))
	}
	if iam.bindPaths[0] != "/bindings/"+prodPolicy {
		t.Errorf("bound %s, want the prod DtWiz Ingestion User policy", iam.bindPaths[0])
	}
	if groups, _ := iam.bindings[0]["groups"].([]any); len(groups) != 1 || groups[0] != fakeGroup {
		t.Errorf("bound groups %v, want [%s]", iam.bindings[0]["groups"], fakeGroup)
	}
	if iam.tokens[0]["userUuid"] != fakeUser {
		t.Errorf("token for %v, want %s", iam.tokens[0]["userUuid"], fakeUser)
	}
	if scopes, _ := iam.tokens[0]["scope"].([]any); len(scopes) != len(TokenScopes) {
		t.Errorf("token has %d scopes, want %d", len(scopes), len(TokenScopes))
	}
	if iam.auth[0] != "Bearer test-access" {
		t.Errorf("IAM calls authorized with %q, want the session's access token", iam.auth[0])
	}
	if stored, err := keyring.Get("dtwiz", testHost+".platform-token"); err != nil || stored != fakeTokenValue {
		t.Errorf("platform token not stored in the keyring (err %v)", err)
	}
	s := readIndex(t, dir)[0]
	if s["service_user"] != fakeUser || s["token_version"] != float64(TokenScopesVersion) {
		t.Errorf("auth config has service user %v, token version %v", s["service_user"], s["token_version"])
	}
}

func TestPlatformToken_Stored_ReusedWithoutCalls(t *testing.T) {
	// Arrange
	isolate(t)
	auth := &fakeAuth{}
	iam := &fakeIAM{}
	client := provisionClient(t, auth, iam)
	if _, err := client.PlatformToken(context.Background(), testEnv); err != nil {
		t.Fatalf("first PlatformToken: %v", err)
	}
	refreshes := auth.refreshes

	// Act
	got, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	if got.Token != fakeTokenValue || got.Created {
		t.Errorf("got created %v, want the stored token", got.Created)
	}
	if len(iam.users) != 1 || len(iam.tokens) != 1 || auth.refreshes != refreshes {
		t.Errorf("reuse made calls: %d service users, %d tokens, %d refreshes", len(iam.users), len(iam.tokens), auth.refreshes-refreshes)
	}
}

func TestPlatformToken_RecordsCreationTime(t *testing.T) {
	// Arrange
	isolate(t)
	client := provisionClient(t, &fakeAuth{}, &fakeIAM{})
	before := time.Now()

	// Act
	created, err := client.PlatformToken(context.Background(), testEnv)
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	loaded, err := client.PlatformToken(context.Background(), testEnv)
	if err != nil {
		t.Fatalf("second PlatformToken: %v", err)
	}
	stored, err := StoredPlatformToken(testEnv)
	if err != nil {
		t.Fatalf("StoredPlatformToken: %v", err)
	}

	// Assert
	if created.CreatedAt.Before(before.Add(-time.Second)) || time.Since(created.CreatedAt) > time.Minute {
		t.Errorf("CreatedAt = %v, want about now", created.CreatedAt)
	}
	if !loaded.CreatedAt.Equal(created.CreatedAt) || !stored.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("loaded %v and stored %v, want the creation time %v", loaded.CreatedAt, stored.CreatedAt, created.CreatedAt)
	}
}

func TestPlatformToken_OlderScopeVersion_NewTokenOnSameServiceUser(t *testing.T) {
	// Arrange
	dir := isolate(t)
	iam := &fakeIAM{}
	client := provisionClient(t, &fakeAuth{}, iam)
	if _, err := client.PlatformToken(context.Background(), testEnv); err != nil {
		t.Fatalf("first PlatformToken: %v", err)
	}
	setTokenVersion(t, dir, TokenScopesVersion-1)

	// Act
	got, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	if !got.Created || got.ServiceUser != fakeUser {
		t.Errorf("got created %v for %q, want a new token for %s", got.Created, got.ServiceUser, fakeUser)
	}
	if len(iam.users) != 1 || len(iam.tokens) != 2 {
		t.Errorf("calls: %d service users, %d tokens; want 1 and 2", len(iam.users), len(iam.tokens))
	}
	if v := readIndex(t, dir)[0]["token_version"]; v != float64(TokenScopesVersion) {
		t.Errorf("token version %v, want %d", v, TokenScopesVersion)
	}
}

func TestPlatformToken_BindingExists_Succeeds(t *testing.T) {
	// Arrange
	isolate(t)
	iam := &fakeIAM{bound: true}
	client := provisionClient(t, &fakeAuth{}, iam)

	// Act
	got, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	if got.Token != fakeTokenValue {
		t.Error("no token after an existing binding")
	}
}

func TestPlatformToken_Forbidden_ReturnsNotAllowedAndStoresNothing(t *testing.T) {
	// Arrange
	dir := isolate(t)
	iam := &fakeIAM{forbid: true}
	client := provisionClient(t, &fakeAuth{}, iam)

	// Act
	_, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if !errors.Is(err, ErrProvisioningNotAllowed) {
		t.Fatalf("err = %v, want ErrProvisioningNotAllowed", err)
	}
	if _, err := keyring.Get("dtwiz", testHost+".platform-token"); err == nil {
		t.Error("a platform token was stored")
	}
	if s := readIndex(t, dir)[0]; s["service_user"] != nil || s["token_version"] != nil {
		t.Errorf("auth config changed: service user %v, token version %v", s["service_user"], s["token_version"])
	}
}

func TestPlatformToken_SessionRejected_ReturnsNoSession(t *testing.T) {
	// Arrange
	isolate(t)
	auth := &fakeAuth{}
	iam := &fakeIAM{}
	client := provisionClient(t, auth, iam)
	auth.refreshErr = errors.New("invalid_grant")

	// Act
	_, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if !errors.Is(err, ErrNoSession) {
		t.Fatalf("err = %v, want ErrNoSession", err)
	}
	if len(iam.users) != 0 {
		t.Error("called the IAM API without a session")
	}
}

func TestPlatformToken_NotLoggedIn_ReturnsNoSession(t *testing.T) {
	// Arrange
	isolate(t)
	client := (&fakeAuth{}).client().WithAPI((&fakeIAM{}).start(t))

	// Act
	_, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if !errors.Is(err, ErrNoSession) {
		t.Fatalf("err = %v, want ErrNoSession", err)
	}
}

func TestPlatformToken_NamesServiceUserAfterEmail(t *testing.T) {
	// Arrange
	isolate(t)
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"jane@example.com"}`))
	iam := &fakeIAM{}
	client := provisionClient(t, &fakeAuth{access: "h." + payload + ".s"}, iam)

	// Act
	_, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	if name := iam.users[0]["name"]; name != "dtwiz-service-user (jane@example.com)" {
		t.Errorf("service user name %v", name)
	}
	if tags, _ := iam.users[0]["tags"].([]any); !slices.Contains(tags, any("dtwiz")) {
		t.Errorf("service user tags %v, want dtwiz", tags)
	}
}

func TestPlatformToken_FileStorage_StoresTokenInFile(t *testing.T) {
	// Arrange
	dir := isolate(t)
	t.Setenv("DTWIZ_TOKEN_STORAGE", "file")
	client := provisionClient(t, &fakeAuth{}, &fakeIAM{})

	// Act
	_, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "tokens", testHost+".platform-token"))
	if err != nil || string(data) != fakeTokenValue {
		t.Errorf("platform token file missing or wrong (err %v)", err)
	}
	if _, err := keyring.Get("dtwiz", testHost+".platform-token"); err == nil {
		t.Error("platform token also stored in the keyring")
	}
}

func TestPlatformToken_AfterLogoutAndLogin_ReusesServiceUser(t *testing.T) {
	// Arrange
	dir := isolate(t)
	iam := &fakeIAM{}
	client := provisionClient(t, &fakeAuth{}, iam)
	first, err := client.PlatformToken(context.Background(), testEnv)
	if err != nil {
		t.Fatalf("first PlatformToken: %v", err)
	}
	if _, err := client.Logout(testEnv); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	login(t, client, testEnv)

	// Act
	got, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	if !got.Created || got.ServiceUser != fakeUser {
		t.Errorf("got created %v for %q, want a new token for %s", got.Created, got.ServiceUser, fakeUser)
	}
	if got.ServiceUserName == "" || got.ServiceUserName != first.ServiceUserName {
		t.Errorf("service user name = %q, want %q kept through logout", got.ServiceUserName, first.ServiceUserName)
	}
	if len(iam.users) != 1 || len(iam.tokens) != 2 {
		t.Errorf("calls: %d service users, %d tokens; want 1 and 2", len(iam.users), len(iam.tokens))
	}
	data, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	if err != nil {
		t.Fatalf("read auth config: %v", err)
	}
	if strings.Contains(string(data), "logged_out_service_users") {
		t.Error("the kept service user was not cleared after the new login")
	}
}

func TestPlatformToken_ServiceUserDeleted_CreatesNewServiceUser(t *testing.T) {
	// Arrange
	dir := isolate(t)
	iam := &fakeIAM{}
	client := provisionClient(t, &fakeAuth{}, iam)
	if _, err := client.PlatformToken(context.Background(), testEnv); err != nil {
		t.Fatalf("first PlatformToken: %v", err)
	}
	if _, err := client.Logout(testEnv); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	iam.deleted = true
	login(t, client, testEnv)

	// Act
	got, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	if !got.Created || got.ServiceUser != newUser {
		t.Errorf("got created %v for %q, want a new token for %s", got.Created, got.ServiceUser, newUser)
	}
	if len(iam.users) != 2 {
		t.Errorf("service users created = %d, want 2", len(iam.users))
	}
	if last := iam.tokens[len(iam.tokens)-1]; last["userUuid"] != newUser {
		t.Errorf("last token for %v, want %s", last["userUuid"], newUser)
	}
	s := readIndex(t, dir)[0]
	if s["service_user"] != newUser || s["service_user_group"] != newGroup {
		t.Errorf("stored service user %v, group %v; want %s, %s", s["service_user"], s["service_user_group"], newUser, newGroup)
	}
}

func TestPlatformToken_NewServiceUserNotFound_ReturnsErrorWithoutRetry(t *testing.T) {
	// Arrange
	isolate(t)
	iam := &fakeIAM{missing: true}
	client := provisionClient(t, &fakeAuth{}, iam)

	// Act
	_, err := client.PlatformToken(context.Background(), testEnv)

	// Assert
	if !errors.Is(err, errServiceUserGone) {
		t.Fatalf("err = %v, want errServiceUserGone", err)
	}
	if len(iam.users) != 1 {
		t.Errorf("service users created = %d, want 1", len(iam.users))
	}
}

func TestDiscardPlatformToken_NextCallCreatesTokenOnSameServiceUser(t *testing.T) {
	// Arrange
	dir := isolate(t)
	iam := &fakeIAM{}
	client := provisionClient(t, &fakeAuth{}, iam)
	if _, err := client.PlatformToken(context.Background(), testEnv); err != nil {
		t.Fatalf("first PlatformToken: %v", err)
	}

	// Act
	err := DiscardPlatformToken(testEnv)

	// Assert
	if err != nil {
		t.Fatalf("DiscardPlatformToken: %v", err)
	}
	if _, err := keyring.Get("dtwiz", testHost+".platform-token"); err == nil {
		t.Error("platform token still in the keyring")
	}
	if _, ok := storedRefreshToken(t, testHost); !ok {
		t.Error("the session's refresh token was removed")
	}
	if s := readIndex(t, dir)[0]; s["service_user"] != fakeUser {
		t.Errorf("service user = %v, want %s kept", s["service_user"], fakeUser)
	}
	got, err := client.PlatformToken(context.Background(), testEnv)
	if err != nil || !got.Created || got.ServiceUser != fakeUser {
		t.Errorf("next PlatformToken = %+v (err %v), want a new token for %s", got, err, fakeUser)
	}
	if len(iam.users) != 1 || len(iam.tokens) != 2 {
		t.Errorf("calls: %d service users, %d tokens; want 1 and 2", len(iam.users), len(iam.tokens))
	}
}

func TestDiscardPlatformToken_NotLoggedIn_ReturnsNoSession(t *testing.T) {
	// Arrange
	isolate(t)

	// Act
	err := DiscardPlatformToken(testEnv)

	// Assert
	if !errors.Is(err, ErrNoSession) {
		t.Errorf("err = %v, want ErrNoSession", err)
	}
}
