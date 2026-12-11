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

	"github.com/zalando/go-keyring"
)

const (
	testHost       = "abc12345.apps.dynatrace.com"
	prodPolicy     = "b803f44e-6241-4364-a705-8bc906a439d6"
	fakeUser       = "11111111-1111-1111-1111-111111111111"
	fakeGroup      = "22222222-2222-2222-2222-222222222222"
	fakeTokenValue = "dt0s16.FAKE.secret"
)

// fakeIAM serves the tenant's reserved IAM API and records the calls.
type fakeIAM struct {
	mu sync.Mutex
	// forbid answers every call with 403; bound answers bindings with
	// "binding already exists".
	forbid bool
	bound  bool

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
		_, _ = w.Write([]byte(`{"uuid":"` + fakeUser + `","groupUuid":"` + fakeGroup + `"}`))
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/bindings/"):
		f.bindings = append(f.bindings, body)
		f.bindPaths = append(f.bindPaths, path)
		if f.bound {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":400,"message":"such binding already exists"}}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && path == "/platform-token":
		f.tokens = append(f.tokens, body)
		_, _ = w.Write([]byte(`{"tokenId":"dt0s16.FAKE","token":"` + fakeTokenValue + `"}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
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

func TestLogin_Again_KeepsServiceUserAndToken(t *testing.T) {
	// Arrange
	dir := isolate(t)
	auth := &fakeAuth{}
	iam := &fakeIAM{}
	client := provisionClient(t, auth, iam)
	if _, err := client.PlatformToken(context.Background(), testEnv); err != nil {
		t.Fatalf("PlatformToken: %v", err)
	}
	auth.refreshErr = errors.New("invalid_grant")

	// Act
	_, err := client.Login(context.Background(), testEnv)

	// Assert
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if auth.calls != 2 {
		t.Fatalf("browser logins = %d, want 2", auth.calls)
	}
	s := readIndex(t, dir)[0]
	if s["service_user"] != fakeUser || s["token_version"] != float64(TokenScopesVersion) {
		t.Errorf("new login dropped the service user or token: %v, %v", s["service_user"], s["token_version"])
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
