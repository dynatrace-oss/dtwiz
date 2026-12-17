package installer

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatih/color"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
)

// nodesResp builds records for the smartscapeNodes query (type + count fields).
func nodesResp(rows ...struct {
	typeName string
	count    int
}) []map[string]interface{} {
	var records []map[string]interface{}
	for _, row := range rows {
		records = append(records, map[string]interface{}{
			"type":  row.typeName,
			"count": float64(row.count),
		})
	}
	return records
}

// ── parseNodes ──────────────────────────────────────────────────────────────

func TestParseNodes_NilResponse(t *testing.T) {
	cloud, k8s := parseNodes(nil)
	if cloud.Count != 0 || k8s.Count != 0 {
		t.Errorf("nil response must yield zero counts, got cloud=%d k8s=%d", cloud.Count, k8s.Count)
	}
}

func TestParseNodes_ZeroCountRowsIgnored(t *testing.T) {
	resp := nodesResp(
		struct {
			typeName string
			count    int
		}{"AWS_EC2_INSTANCE", 0},
		struct {
			typeName string
			count    int
		}{"K8S_CLUSTER", 0},
	)
	cloud, k8s := parseNodes(resp)
	if cloud.Count != 0 || k8s.Count != 0 {
		t.Errorf("zero-count rows must not contribute, got cloud=%d k8s=%d", cloud.Count, k8s.Count)
	}
}

func TestParseNodes_AWSEntitiesGoToCloud(t *testing.T) {
	resp := nodesResp(struct {
		typeName string
		count    int
	}{"AWS_EC2_INSTANCE", 7})
	cloud, k8s := parseNodes(resp)
	if cloud.Count != 7 {
		t.Errorf("AWS_ entities must count as cloud, got cloud.Count=%d", cloud.Count)
	}
	if k8s.Count != 0 {
		t.Errorf("AWS_ entities must not count as k8s, got k8s.Count=%d", k8s.Count)
	}
	if !strings.Contains(cloud.Details, "ec2 instances") {
		t.Errorf("cloud detail should contain humanized AWS type, got %q", cloud.Details)
	}
}

func TestParseNodes_AzureEntitiesGoToCloud(t *testing.T) {
	resp := nodesResp(struct {
		typeName string
		count    int
	}{"AZURE_MICROSOFT_VIRTUAL_MACHINE", 3})
	cloud, k8s := parseNodes(resp)
	if cloud.Count != 3 {
		t.Errorf("AZURE_ entities must count as cloud, got cloud.Count=%d", cloud.Count)
	}
	if k8s.Count != 0 {
		t.Errorf("AZURE_ entities must not count as k8s, got k8s.Count=%d", k8s.Count)
	}
	// AZURE_MICROSOFT_ prefix stripped → "virtual machine" → humanized
	if !strings.Contains(cloud.Details, "virtual machine") {
		t.Errorf("cloud detail should contain humanized Azure type, got %q", cloud.Details)
	}
}

func TestParseNodes_GCPEntitiesGoToCloud(t *testing.T) {
	resp := nodesResp(struct {
		typeName string
		count    int
	}{"GCP_CLOUD_RUN_SERVICE", 4})
	cloud, k8s := parseNodes(resp)
	if cloud.Count != 4 {
		t.Errorf("GCP_ entities must count as cloud, got cloud.Count=%d", cloud.Count)
	}
	if k8s.Count != 0 {
		t.Errorf("GCP_ entities must not count as k8s, got k8s.Count=%d", k8s.Count)
	}
	if !strings.Contains(cloud.Details, "cloud run service") {
		t.Errorf("cloud detail should contain humanized GCP type, got %q", cloud.Details)
	}
}

func TestParseNodes_K8sAndContainerGoToKubernetes(t *testing.T) {
	resp := nodesResp(
		struct {
			typeName string
			count    int
		}{"K8S_CLUSTER", 2},
		struct {
			typeName string
			count    int
		}{"CONTAINER", 5},
	)
	cloud, k8s := parseNodes(resp)
	if k8s.Count != 7 {
		t.Errorf("K8S_ + CONTAINER must count as k8s, got k8s.Count=%d", k8s.Count)
	}
	if cloud.Count != 0 {
		t.Errorf("K8S_/CONTAINER must not count as cloud, got cloud.Count=%d", cloud.Count)
	}
}

func TestParseNodes_MixedCloudProvidersAggregateCount(t *testing.T) {
	resp := nodesResp(
		struct {
			typeName string
			count    int
		}{"AWS_EC2_INSTANCE", 10},
		struct {
			typeName string
			count    int
		}{"AZURE_MICROSOFT_VIRTUAL_MACHINE", 5},
		struct {
			typeName string
			count    int
		}{"GCP_CLOUD_RUN_SERVICE", 3},
		struct {
			typeName string
			count    int
		}{"K8S_NODE", 8},
	)
	cloud, k8s := parseNodes(resp)
	if cloud.Count != 18 {
		t.Errorf("mixed cloud count must be 10+5+3=18, got %d", cloud.Count)
	}
	if k8s.Count != 8 {
		t.Errorf("k8s count must be 8, got %d", k8s.Count)
	}
	// All three providers' breakdowns must appear in details.
	if !strings.Contains(cloud.Details, "ec2 instances") {
		t.Errorf("AWS breakdown missing from cloud details: %q", cloud.Details)
	}
	if !strings.Contains(cloud.Details, "virtual machine") {
		t.Errorf("Azure breakdown missing from cloud details: %q", cloud.Details)
	}
	if !strings.Contains(cloud.Details, "cloud run service") {
		t.Errorf("GCP breakdown missing from cloud details: %q", cloud.Details)
	}
}

func TestParseNodes_UnknownTypesIgnored(t *testing.T) {
	resp := nodesResp(struct {
		typeName string
		count    int
	}{"SERVICE", 99})
	cloud, k8s := parseNodes(resp)
	if cloud.Count != 0 || k8s.Count != 0 {
		t.Errorf("unknown type must not contribute to any section, got cloud=%d k8s=%d", cloud.Count, k8s.Count)
	}
}

func TestParseNodes_CloudDetailsEmptyWhenNoCloudEntities(t *testing.T) {
	resp := nodesResp(struct {
		typeName string
		count    int
	}{"K8S_CLUSTER", 2})
	cloud, _ := parseNodes(resp)
	if cloud.Details != "" {
		t.Errorf("cloud.Details must be empty when no cloud entities present, got %q", cloud.Details)
	}
}

func TestParseServices(t *testing.T) {
	var records []map[string]interface{}
	for _, name := range []string{"checkout", "catalog", "payment", "shipping", "frontend", "worker"} {
		records = append(records, map[string]interface{}{"name": name})
	}

	sec := parseServices(records)
	if sec.Count != 6 {
		t.Fatalf("service count = %d, want 6", sec.Count)
	}
	if sec.Link == "" {
		t.Fatal("service link must be set")
	}
	if !strings.Contains(sec.Details, "checkout, catalog, payment, shipping, frontend +1 more") {
		t.Fatalf("service details = %q", sec.Details)
	}
}

func TestParseServices_Empty(t *testing.T) {
	if got := parseServices(nil); got.Count != 0 || got.Details != "" || got.Link == "" {
		t.Fatalf("parseServices(nil) = %#v, want empty section with link", got)
	}
}

type hostRow struct {
	id       string
	name     string
	typeName string
}

func hostsResp(rows ...hostRow) []map[string]interface{} {
	var records []map[string]interface{}
	for _, row := range rows {
		records = append(records, map[string]interface{}{
			"id":   row.id,
			"name": row.name,
			"type": row.typeName,
		})
	}
	return records
}

func TestParseHosts_RegularAndOtelHosts(t *testing.T) {
	sec := parseHosts(hostsResp(
		hostRow{id: "HOST-51166F7740C48393", name: "dt-host", typeName: "HOST"},
		hostRow{id: "OTEL_HOST-D4D6C7D01659A0E6", name: "otel-host", typeName: "OTEL_HOST"},
	))

	if sec.Count != 2 {
		t.Fatalf("host count = %d, want 2", sec.Count)
	}
	if len(sec.Items) != 2 {
		t.Fatalf("host items = %d, want 2", len(sec.Items))
	}
	if sec.Items[0].Label != "dt-host" || !strings.Contains(sec.Items[0].Link, "fullPageId=HOST-51166F7740C48393") {
		t.Fatalf("regular host item = %#v", sec.Items[0])
	}
	if sec.Items[1].Label != "otel-host" || !strings.Contains(sec.Items[1].Link, "detailsId=OTEL_HOST-D4D6C7D01659A0E6") || !strings.Contains(sec.Items[1].Link, "sidebarOpen=false") {
		t.Fatalf("otel host item = %#v", sec.Items[1])
	}
}

func TestParseHosts_IgnoresIncompleteAndUnknownRows(t *testing.T) {
	sec := parseHosts(hostsResp(
		hostRow{id: "HOST-valid", name: "valid", typeName: "HOST"},
		hostRow{id: "", name: "missing-id", typeName: "HOST"},
		hostRow{id: "HOST-missing-name", name: "", typeName: "HOST"},
		hostRow{id: "SERVICE-1", name: "service", typeName: "SERVICE"},
	))

	if sec.Count != 1 {
		t.Fatalf("host count = %d, want 1", sec.Count)
	}
	if len(sec.Items) != 1 || sec.Items[0].Label != "valid" {
		t.Fatalf("host items = %#v, want only valid host", sec.Items)
	}
}

func TestParseHosts_TruncatesDetails(t *testing.T) {
	rows := make([]hostRow, 0, 6)
	for index := 1; index <= 6; index++ {
		rows = append(rows, hostRow{id: fmt.Sprintf("HOST-%d", index), name: fmt.Sprintf("host-%d", index), typeName: "HOST"})
	}

	sec := parseHosts(hostsResp(rows...))
	if sec.Count != 6 {
		t.Fatalf("host count = %d, want 6", sec.Count)
	}
	if len(sec.Items) != 5 {
		t.Fatalf("host items = %d, want 5", len(sec.Items))
	}
	if sec.Details != "+1 more" {
		t.Fatalf("host detail suffix = %q, want +1 more", sec.Details)
	}
}

func TestParseRelationships(t *testing.T) {
	var records []map[string]interface{}
	for _, row := range []struct {
		typeName string
		count    interface{}
	}{
		{typeName: "CALLS", count: float64(1200)},
		{typeName: "RUNS_ON", count: json.Number("25")},
		{typeName: "IGNORED", count: 0},
	} {
		records = append(records, map[string]interface{}{"type": row.typeName, "count": row.count})
	}

	sec := parseRelationships(records)
	if sec.Count != 1225 {
		t.Fatalf("relationship count = %d, want 1225", sec.Count)
	}
	if !strings.Contains(sec.Details, "1,200 calls") || !strings.Contains(sec.Details, "25 runs on") {
		t.Fatalf("relationship details = %q", sec.Details)
	}
}

func TestParseExceptions(t *testing.T) {
	sec := parseExceptions([]map[string]interface{}{{"count": "42"}})
	if sec.Count != 42 {
		t.Fatalf("exception count = %d, want 42", sec.Count)
	}
	if sec.Link == "" {
		t.Fatal("exception link must be set")
	}
}

func TestFormatElapsed(t *testing.T) {
	tests := []struct {
		duration time.Duration
		want     string
	}{
		{duration: 3 * time.Second, want: "3s"},
		{duration: 65 * time.Second, want: "1m 5s"},
	}
	for _, tt := range tests {
		if got := display.FormatElapsed(tt.duration); got != tt.want {
			t.Fatalf("display.FormatElapsed(%s) = %q, want %q", tt.duration, got, tt.want)
		}
	}
}

func TestFormatCountAndToInt(t *testing.T) {
	if got := display.FormatCount(1234567); got != "1,234,567" {
		t.Fatalf("display.FormatCount() = %q, want 1,234,567", got)
	}
	for _, tt := range []struct {
		input interface{}
		want  int
	}{
		{input: float64(12), want: 12},
		{input: json.Number("34"), want: 34},
		{input: 56, want: 56},
		{input: "78", want: 78},
		{input: "bad", want: 0},
		{input: nil, want: 0},
	} {
		if got := toInt(tt.input); got != tt.want {
			t.Fatalf("toInt(%#v) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestTermHyperlink(t *testing.T) {
	if got := termHyperlink("https://example.com", "Example", false); got != "Example (https://example.com)" {
		t.Fatalf("plain hyperlink = %q", got)
	}
	if got := termHyperlink("https://example.com", "Example", true); !strings.Contains(got, "\033]8;;https://example.com") || !strings.Contains(got, "Example") {
		t.Fatalf("tty hyperlink = %q", got)
	}
}

// helper: build records with the given (resource type, count) rows.
func cloudResp(rows ...struct {
	rt    string
	count int
}) []map[string]interface{} {
	var records []map[string]interface{}
	for _, row := range rows {
		rec := map[string]interface{}{}
		if row.rt != "" {
			rec["aws.resource.type"] = row.rt
		}
		rec["count"] = float64(row.count) // JSON numbers decode as float64
		records = append(records, rec)
	}
	return records
}

func TestParseCloudPlatformSignals_EmptyInputs(t *testing.T) {
	if got := parseCloudPlatformSignals(nil, nil); got != "" {
		t.Errorf("nil inputs: got %q, want empty string", got)
	}
	if got := parseCloudPlatformSignals(cloudResp(), cloudResp()); got != "" {
		t.Errorf("empty responses: got %q, want empty string", got)
	}
}

func TestParseCloudPlatformSignals_IgnoresMissingResourceType(t *testing.T) {
	// Row with no aws.resource.type and a row with count=0 must be ignored.
	metrics := cloudResp(
		struct {
			rt    string
			count int
		}{"", 100},
		struct {
			rt    string
			count int
		}{"AWS::Lambda::Function", 0},
	)
	if got := parseCloudPlatformSignals(metrics, nil); got != "" {
		t.Errorf("expected empty output, got %q", got)
	}
}

func TestParseCloudPlatformSignals_StripsAWSPrefixAndCountsTypes(t *testing.T) {
	metrics := cloudResp(
		struct {
			rt    string
			count int
		}{"AWS::Lambda::Function", 10},
		struct {
			rt    string
			count int
		}{"AWS::RDS::DBInstance", 5},
	)
	got := parseCloudPlatformSignals(metrics, nil)
	if !strings.Contains(got, "cloud signals (2 types):") {
		t.Errorf("missing type count header in %q", got)
	}
	if !strings.Contains(got, "Lambda::Function") {
		t.Errorf("missing Lambda label in %q", got)
	}
	if !strings.Contains(got, "RDS::DBInstance") {
		t.Errorf("missing RDS label in %q", got)
	}
	if strings.Contains(got, "AWS::") {
		t.Errorf("AWS:: prefix not stripped: %q", got)
	}
}

func TestParseCloudPlatformSignals_DedupsMetricsAndLogsByType(t *testing.T) {
	metrics := cloudResp(struct {
		rt    string
		count int
	}{"AWS::Lambda::Function", 10})
	logs := cloudResp(struct {
		rt    string
		count int
	}{"AWS::Lambda::Function", 5})

	got := parseCloudPlatformSignals(metrics, logs)
	// Same type from both sources must count once.
	if !strings.Contains(got, "cloud signals (1 type):") {
		t.Errorf("dedup failed, got %q", got)
	}
}

func TestParseCloudPlatformSignals_TopFiveWithMoreSuffix(t *testing.T) {
	metrics := cloudResp(
		struct {
			rt    string
			count int
		}{"AWS::A", 100},
		struct {
			rt    string
			count int
		}{"AWS::B", 90},
		struct {
			rt    string
			count int
		}{"AWS::C", 80},
		struct {
			rt    string
			count int
		}{"AWS::D", 70},
		struct {
			rt    string
			count int
		}{"AWS::E", 60},
		struct {
			rt    string
			count int
		}{"AWS::F", 50},
		struct {
			rt    string
			count int
		}{"AWS::G", 40},
	)
	got := parseCloudPlatformSignals(metrics, nil)
	if !strings.Contains(got, "cloud signals (7 types):") {
		t.Errorf("expected 7-type header, got %q", got)
	}
	if !strings.Contains(got, "+2 more") {
		t.Errorf("expected '+2 more' suffix, got %q", got)
	}
	// F and G must not appear in the truncated label list.
	if strings.Contains(got, " F") || strings.Contains(got, " G") {
		t.Errorf("expected F and G to be truncated, got %q", got)
	}
}

func TestParseCloudPlatformSignals_DeterministicOrderOnTies(t *testing.T) {
	// Two types with the same count must render in stable typeName order
	// across multiple invocations (regression: map iteration was random).
	build := func() string {
		metrics := cloudResp(
			struct {
				rt    string
				count int
			}{"AWS::Zebra", 5},
			struct {
				rt    string
				count int
			}{"AWS::Apple", 5},
			struct {
				rt    string
				count int
			}{"AWS::Mango", 5},
		)
		return parseCloudPlatformSignals(metrics, nil)
	}
	first := build()
	for i := 0; i < 20; i++ {
		if got := build(); got != first {
			t.Fatalf("non-deterministic output:\n  first = %q\n  iter %d = %q", first, i, got)
		}
	}
	// Tie-break should be alphabetical typeName ascending.
	apple := strings.Index(first, "Apple")
	mango := strings.Index(first, "Mango")
	zebra := strings.Index(first, "Zebra")
	if !(apple < mango && mango < zebra) {
		t.Errorf("tie-break order wrong: %q (apple=%d mango=%d zebra=%d)", first, apple, mango, zebra)
	}
}

func TestParseCloudPlatformSignals_SingularPlural(t *testing.T) {
	one := cloudResp(struct {
		rt    string
		count int
	}{"AWS::Lambda::Function", 1})
	got := parseCloudPlatformSignals(one, nil)
	if !strings.Contains(got, "(1 type):") {
		t.Errorf("singular form missing, got %q", got)
	}
	if strings.Contains(got, "(1 types):") {
		t.Errorf("incorrect plural for 1, got %q", got)
	}
}

func TestShortResourceType(t *testing.T) {
	cases := map[string]string{
		"AWS::Lambda::Function": "Lambda::Function",
		"AWS::RDS::DBInstance":  "RDS::DBInstance",
		"Lambda::Function":      "Lambda::Function", // already stripped
		"":                      "",
	}
	for in, want := range cases {
		if got := shortResourceType(in); got != want {
			t.Errorf("shortResourceType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPlural(t *testing.T) {
	if plural(1) != "" {
		t.Errorf("plural(1) = %q, want empty", plural(1))
	}
	if plural(0) != "s" || plural(2) != "s" || plural(99) != "s" {
		t.Errorf("plural(n!=1) should be \"s\"")
	}
}

func TestDqlEscapeString(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain account id", "123456789012", "123456789012"},
		{"empty", "", ""},
		{"double quote", `12"34`, `12\"34`},
		{"backslash", `a\b`, `a\\b`},
		{"backslash before quote", `a\"b`, `a\\\"b`},
		{"closing quote injection attempt", `" or "1"=="1`, `\" or \"1\"==\"1`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := dqlEscapeString(tc.in); got != tc.want {
				t.Errorf("dqlEscapeString(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPollAllCloudFilter_EscapesAccountID(t *testing.T) {
	// Sanity check: the formatted filter wraps the escaped value in
	// double quotes — so a quote in the input must not terminate the literal.
	got := fmt.Sprintf(`| filter aws.account.id == "%s" `, dqlEscapeString(`"; drop everything`))
	want := `| filter aws.account.id == "\"; drop everything" `
	if got != want {
		t.Errorf("filter clause = %q, want %q", got, want)
	}
}

func TestPollAllQueriesHosts(t *testing.T) {
	var mu sync.Mutex
	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode query payload: %v", err)
		}

		mu.Lock()
		queries = append(queries, payload.Query)
		mu.Unlock()

		records := []map[string]interface{}{}
		if strings.Contains(payload.Query, `fields id, name, type`) {
			records = append(records, map[string]interface{}{
				"id":   "HOST-51166F7740C48393",
				"name": "dt-host",
				"type": "HOST",
			})
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]interface{}{
			"result": map[string]interface{}{"records": records},
		}); err != nil {
			t.Fatalf("encode query response: %v", err)
		}
	}))
	defer server.Close()

	state := pollAll(server.URL, "dt0s16.token", "now()-1h", "", &watchQueryState{})
	if state.Hosts.Count != 1 {
		t.Fatalf("host count = %d, want 1", state.Hosts.Count)
	}

	foundHostQuery := false
	for _, query := range queries {
		if strings.Contains(query, `type == "HOST"`) && strings.Contains(query, `type == "OTEL_HOST"`) {
			foundHostQuery = true
			break
		}
	}
	if !foundHostQuery {
		t.Fatalf("host query not found in queries: %#v", queries)
	}
}

func TestPollAllScopesServicesHostsNodesAndEdgesToFromClause(t *testing.T) {
	var mu sync.Mutex
	queries := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode query payload: %v", err)
		}

		mu.Lock()
		switch {
		case strings.Contains(payload.Query, "smartscapeNodes SERVICE"):
			queries["services"] = payload.Query
		case strings.Contains(payload.Query, `fields id, name, type`):
			queries["hosts"] = payload.Query
		case strings.Contains(payload.Query, "summarize count=count(), by:{type}") && strings.Contains(payload.Query, "smartscapeNodes"):
			queries["nodes"] = payload.Query
		case strings.Contains(payload.Query, "smartscapeEdges"):
			queries["relationships"] = payload.Query
		}
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]interface{}{
			"result": map[string]interface{}{"records": []map[string]interface{}{}},
		}); err != nil {
			t.Fatalf("encode query response: %v", err)
		}
	}))
	defer server.Close()

	pollAll(server.URL, "dt0s16.token", "2024-01-15T10:30:00Z", "", &watchQueryState{})

	wantFrom := `from:"2024-01-15T10:30:00Z"`
	for _, name := range []string{"services", "hosts", "nodes", "relationships"} {
		if !strings.Contains(queries[name], wantFrom) {
			t.Errorf("%s query = %q, want to contain %q", name, queries[name], wantFrom)
		}
	}
}

func TestPollAllHostsFirstSeen_RecordedOnceOnFirstData(t *testing.T) {
	var mu sync.Mutex
	returnHost := false
	var lastHostsQuery string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode query payload: %v", err)
		}

		var records []map[string]interface{}
		mu.Lock()
		if strings.Contains(payload.Query, `fields id, name, type`) {
			lastHostsQuery = payload.Query
			if returnHost {
				records = append(records, map[string]interface{}{
					"id":   "HOST-51166F7740C48393",
					"name": "dt-host",
					"type": "HOST",
				})
			}
		}
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]interface{}{
			"result": map[string]interface{}{"records": records},
		}); err != nil {
			t.Fatalf("encode query response: %v", err)
		}
	}))
	defer server.Close()

	qs := &watchQueryState{}
	fromClause := "2024-01-15T10:30:00Z"

	state := pollAll(server.URL, "dt0s16.token", fromClause, "", qs)
	if state.Hosts.Count != 0 || qs.hostsFirstSeen != "" {
		t.Fatalf("before any host data: Count=%d hostsFirstSeen=%q, want 0 and empty", state.Hosts.Count, qs.hostsFirstSeen)
	}

	mu.Lock()
	returnHost = true
	mu.Unlock()

	state = pollAll(server.URL, "dt0s16.token", fromClause, "", qs)
	if state.Hosts.Count != 1 {
		t.Fatalf("after host data: Count=%d, want 1", state.Hosts.Count)
	}
	firstSeen := qs.hostsFirstSeen
	if firstSeen == "" || firstSeen == fromClause {
		t.Fatalf("hostsFirstSeen = %q, want a discovered timestamp distinct from fromClause", firstSeen)
	}
	if !strings.HasSuffix(state.Hosts.Link, "tf="+strings.ReplaceAll(firstSeen, ":", "%3A")+"%3Bnow") {
		t.Errorf("Hosts.Link = %q, want scoped to hostsFirstSeen %q, not fromClause", state.Hosts.Link, firstSeen)
	}
	// The query that produced this very discovery was necessarily built before
	// hostsFirstSeen existed, so it still used fromClause.
	mu.Lock()
	queryOnDiscovery := lastHostsQuery
	mu.Unlock()
	if !strings.Contains(queryOnDiscovery, fromClause) {
		t.Errorf("hosts query on discovery poll = %q, want to use fromClause %q", queryOnDiscovery, fromClause)
	}

	state = pollAll(server.URL, "dt0s16.token", fromClause, "", qs)
	if qs.hostsFirstSeen != firstSeen {
		t.Errorf("hostsFirstSeen changed on later poll: got %q, want unchanged %q", qs.hostsFirstSeen, firstSeen)
	}
	// Once hostsFirstSeen is known, subsequent polls narrow the hosts query to
	// it instead of fromClause, keeping the query and its deep link in sync.
	mu.Lock()
	queryAfterDiscovery := lastHostsQuery
	mu.Unlock()
	if !strings.Contains(queryAfterDiscovery, firstSeen) {
		t.Errorf("hosts query after discovery = %q, want to use hostsFirstSeen %q", queryAfterDiscovery, firstSeen)
	}
	_ = state
}

// ── dqlFromLiteral ─────────────────────────────────────────────────────────

func TestDqlFromLiteral_RelativeExpression(t *testing.T) {
	// DQL relative expressions contain parentheses and must not be quoted.
	for _, in := range []string{"now()-1h", "now()-5m", "now()"} {
		if got := dqlFromLiteral(in); got != in {
			t.Errorf("dqlFromLiteral(%q) = %q, want unchanged", in, got)
		}
	}
}

func TestDqlFromLiteral_AbsoluteTimestamp(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"2024-01-15T10:30:00Z", `"2024-01-15T10:30:00Z"`},
		{"2024-06-01T00:00:00+02:00", `"2024-06-01T00:00:00+02:00"`},
	}
	for _, tc := range cases {
		if got := dqlFromLiteral(tc.in); got != tc.want {
			t.Errorf("dqlFromLiteral(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// ── dqlTimestampExpr ───────────────────────────────────────────────────────

func TestDqlTimestampExpr_RelativeExpression(t *testing.T) {
	// Relative expressions already evaluate to a timestamp and must not be wrapped.
	for _, in := range []string{"now()-1h", "now()-5m", "now()"} {
		if got := dqlTimestampExpr(in); got != in {
			t.Errorf("dqlTimestampExpr(%q) = %q, want unchanged", in, got)
		}
	}
}

func TestDqlTimestampExpr_AbsoluteTimestamp(t *testing.T) {
	got := dqlTimestampExpr("2024-01-15T10:30:00Z")
	want := `toTimestamp("2024-01-15T10:30:00Z")`
	if got != want {
		t.Errorf("dqlTimestampExpr(...) = %q, want %q", got, want)
	}
}

// ── quickstartURL ────────────────────────────────────────────────────────

func TestQuickstartURL_AbsoluteTimestamp(t *testing.T) {
	got := quickstartURL("https://abc123.apps.dynatrace.com", "2024-01-15T10:30:00Z")
	want := "https://abc123.apps.dynatrace.com/ui/apps/dynatrace.quickstart/?tf=2024-01-15T10%3A30%3A00Z%3Bnow"
	if got != want {
		t.Errorf("quickstartURL() = %q, want %q", got, want)
	}
}

func TestQuickstartURL_RelativeExpression(t *testing.T) {
	// DQL relative expressions have no fixed point in time, so the tf param
	// is omitted and QuickStart falls back to its own default timeframe.
	got := quickstartURL("https://abc123.apps.dynatrace.com", "now()-1h")
	want := "https://abc123.apps.dynatrace.com/ui/apps/dynatrace.quickstart/"
	if got != want {
		t.Errorf("quickstartURL() = %q, want %q", got, want)
	}
}

func TestQuickstartURL_EmptyFromClause(t *testing.T) {
	got := quickstartURL("https://abc123.apps.dynatrace.com", "")
	want := "https://abc123.apps.dynatrace.com/ui/apps/dynatrace.quickstart/"
	if got != want {
		t.Errorf("quickstartURL() = %q, want %q", got, want)
	}
}

// ── withTimeframe ──────────────────────────────────────────────────────────

func TestWithTimeframe_NoExistingQuery(t *testing.T) {
	got := withTimeframe("/ui/apps/dynatrace.services/explorer-new/services-new", "2024-01-15T10:30:00Z")
	want := "/ui/apps/dynatrace.services/explorer-new/services-new?tf=2024-01-15T10%3A30%3A00Z%3Bnow"
	if got != want {
		t.Errorf("withTimeframe() = %q, want %q", got, want)
	}
}

func TestWithTimeframe_ExistingQueryAppendsWithAmpersand(t *testing.T) {
	got := withTimeframe("/ui/apps/dynatrace.infraops/smartscape/Compute/Hosts?perspective=Health", "2024-01-15T10:30:00Z")
	want := "/ui/apps/dynatrace.infraops/smartscape/Compute/Hosts?perspective=Health&tf=2024-01-15T10%3A30%3A00Z%3Bnow"
	if got != want {
		t.Errorf("withTimeframe() = %q, want %q", got, want)
	}
}

func TestWithTimeframe_RelativeExpressionUnchanged(t *testing.T) {
	path := "/ui/apps/dynatrace.logs/"
	if got := withTimeframe(path, "now()-1h"); got != path {
		t.Errorf("withTimeframe() = %q, want unchanged %q", got, path)
	}
}

func TestWithTimeframe_EmptyInputsUnchanged(t *testing.T) {
	path := "/ui/apps/dynatrace.logs/"
	if got := withTimeframe(path, ""); got != path {
		t.Errorf("withTimeframe() with empty fromClause = %q, want unchanged %q", got, path)
	}
	if got := withTimeframe("", "2024-01-15T10:30:00Z"); got != "" {
		t.Errorf("withTimeframe() with empty path = %q, want empty", got)
	}
}

// ── withRelationshipsTimeframe ────────────────────────────────────────────

func TestWithRelationshipsTimeframe_AbsoluteTimestamp(t *testing.T) {
	got := withRelationshipsTimeframe("/ui/apps/dynatrace.smartscape/view/dynatrace.smartscape.smartscape-on-grail", "2026-07-07T13:18:13Z")
	want := "/ui/apps/dynatrace.smartscape/view/dynatrace.smartscape.smartscape-on-grail#from=2026-07-07T13%3A18%3A13Z&to=now"
	if got != want {
		t.Errorf("withRelationshipsTimeframe() = %q, want %q", got, want)
	}
}

func TestWithRelationshipsTimeframe_RelativeExpressionPassedThrough(t *testing.T) {
	// Unlike withTimeframe, smartscape's hash fragment accepts DQL relative
	// expressions directly (e.g. the app's own default link uses "now()-2h").
	got := withRelationshipsTimeframe("/ui/apps/dynatrace.smartscape/view/dynatrace.smartscape.smartscape-on-grail", "now()-2h")
	want := "/ui/apps/dynatrace.smartscape/view/dynatrace.smartscape.smartscape-on-grail#from=now%28%29-2h&to=now"
	if got != want {
		t.Errorf("withRelationshipsTimeframe() = %q, want %q", got, want)
	}
}

func TestWithRelationshipsTimeframe_EmptyInputsUnchanged(t *testing.T) {
	path := "/ui/apps/dynatrace.smartscape/view/dynatrace.smartscape.smartscape-on-grail"
	if got := withRelationshipsTimeframe(path, ""); got != path {
		t.Errorf("withRelationshipsTimeframe() with empty fromClause = %q, want unchanged %q", got, path)
	}
	if got := withRelationshipsTimeframe("", "2026-07-07T13:18:13Z"); got != "" {
		t.Errorf("withRelationshipsTimeframe() with empty path = %q, want empty", got)
	}
}

// ── withLogsTimeframe ──────────────────────────────────────────────────────

func TestWithLogsTimeframe_AbsoluteTimestamp(t *testing.T) {
	got := withLogsTimeframe("/ui/apps/dynatrace.logs/", "2026-07-07T13:18:13Z")
	want := `/ui/apps/dynatrace.logs/#%7B%22version%22%3A2%2C%22dt.timeframe%22%3A%7B%22from%22%3A%222026-07-07T13%3A18%3A13Z%22%2C%22to%22%3A%22now%28%29%22%7D%7D`
	if got != want {
		t.Errorf("withLogsTimeframe() = %q, want %q", got, want)
	}
}

func TestWithLogsTimeframe_RelativeExpressionPassedThrough(t *testing.T) {
	got := withLogsTimeframe("/ui/apps/dynatrace.logs/", "now()-2h")
	want := `/ui/apps/dynatrace.logs/#%7B%22version%22%3A2%2C%22dt.timeframe%22%3A%7B%22from%22%3A%22now%28%29-2h%22%2C%22to%22%3A%22now%28%29%22%7D%7D`
	if got != want {
		t.Errorf("withLogsTimeframe() = %q, want %q", got, want)
	}
}

func TestWithLogsTimeframe_EmptyInputsUnchanged(t *testing.T) {
	path := "/ui/apps/dynatrace.logs/"
	if got := withLogsTimeframe(path, ""); got != path {
		t.Errorf("withLogsTimeframe() with empty fromClause = %q, want unchanged %q", got, path)
	}
	if got := withLogsTimeframe("", "2026-07-07T13:18:13Z"); got != "" {
		t.Errorf("withLogsTimeframe() with empty path = %q, want empty", got)
	}
}

// ── applyTimeframeLinks ──────────────────────────────────────────────────

func TestApplyTimeframeLinks_ScopesAllSectionsAndHostItems(t *testing.T) {
	state := watchState{
		Services:      watchSection{Link: "/ui/apps/dynatrace.services/explorer-new/services-new"},
		Hosts:         watchSection{Link: "/ui/apps/dynatrace.infraops/smartscape/Compute/Hosts?perspective=Health", Items: []watchDetail{{Label: "host-1", Link: "/ui/apps/dynatrace.infraops/smartscape/Compute/Hosts?perspective=Health&fullPageId=HOST-1"}}},
		Cloud:         watchSection{Link: "/ui/apps/dynatrace.clouds/smartscape/services"},
		Kubernetes:    watchSection{Link: "/ui/apps/dynatrace.kubernetes/smartscape/K8S_CLUSTER"},
		Relationships: watchSection{Link: "/ui/apps/dynatrace.smartscape/view/dynatrace.smartscape.smartscape-on-grail"},
		Logs:          watchSection{Link: "/ui/apps/dynatrace.logs/"},
		Requests:      watchSection{Link: "/ui/apps/dynatrace.distributedtracing/explorer"},
		Exceptions:    watchSection{Link: "/ui/apps/dynatrace.distributedtracing/exceptions"},
	}

	applyTimeframeLinks(&state, "2024-01-15T10:30:00Z", "2024-01-15T10:30:00Z")

	const suffix = "tf=2024-01-15T10%3A30%3A00Z%3Bnow"
	sections := map[string]string{
		"Services":   state.Services.Link,
		"Hosts":      state.Hosts.Link,
		"Cloud":      state.Cloud.Link,
		"Kubernetes": state.Kubernetes.Link,
		"Requests":   state.Requests.Link,
		"Exceptions": state.Exceptions.Link,
	}
	for name, link := range sections {
		if !strings.HasSuffix(link, suffix) {
			t.Errorf("%s.Link = %q, want suffix %q", name, link, suffix)
		}
	}
	if !strings.HasSuffix(state.Hosts.Items[0].Link, suffix) {
		t.Errorf("Hosts.Items[0].Link = %q, want suffix %q", state.Hosts.Items[0].Link, suffix)
	}

	const relSuffix = "#from=2024-01-15T10%3A30%3A00Z&to=now"
	if !strings.HasSuffix(state.Relationships.Link, relSuffix) {
		t.Errorf("Relationships.Link = %q, want suffix %q", state.Relationships.Link, relSuffix)
	}

	const logsSuffix = "#%7B%22version%22%3A2%2C%22dt.timeframe%22%3A%7B%22from%22%3A%222024-01-15T10%3A30%3A00Z%22%2C%22to%22%3A%22now%28%29%22%7D%7D"
	if !strings.HasSuffix(state.Logs.Link, logsSuffix) {
		t.Errorf("Logs.Link = %q, want suffix %q", state.Logs.Link, logsSuffix)
	}
}

// ── parseLogs ──────────────────────────────────────────────────────────────

// logsResp builds records for the logs query (loglevel + count fields).
func logsResp(rows ...struct {
	level string
	count int
}) []map[string]interface{} {
	var records []map[string]interface{}
	for _, row := range rows {
		records = append(records, map[string]interface{}{
			"loglevel": row.level,
			"count":    float64(row.count),
		})
	}
	return records
}

func TestParseLogs_NilResponse(t *testing.T) {
	sec := parseLogs(nil)
	if sec.Count != 0 || sec.Details != "" {
		t.Errorf("nil response must yield empty section, got count=%d details=%q", sec.Count, sec.Details)
	}
}

func TestParseLogs_EmptyRecords(t *testing.T) {
	sec := parseLogs(nil)
	if sec.Count != 0 {
		t.Errorf("empty records must yield Count=0, got %d", sec.Count)
	}
}

func TestParseLogs_SingleLevel(t *testing.T) {
	resp := logsResp(struct {
		level string
		count int
	}{"info", 42})
	sec := parseLogs(resp)
	if sec.Count != 42 {
		t.Errorf("Count = %d, want 42", sec.Count)
	}
	if !strings.Contains(sec.Details, "42 info") {
		t.Errorf("Details = %q, want '42 info'", sec.Details)
	}
}

func TestParseLogs_AllLevelsBreakdown(t *testing.T) {
	resp := logsResp(
		struct {
			level string
			count int
		}{"info", 100},
		struct {
			level string
			count int
		}{"warn", 20},
		struct {
			level string
			count int
		}{"error", 5},
	)
	sec := parseLogs(resp)
	if sec.Count != 125 {
		t.Errorf("total count = %d, want 125", sec.Count)
	}
	for _, want := range []string{"100 info", "20 warn", "5 error"} {
		if !strings.Contains(sec.Details, want) {
			t.Errorf("Details = %q, missing %q", sec.Details, want)
		}
	}
}

func TestParseLogs_UnknownLevelCountedNotShown(t *testing.T) {
	// "debug" and empty-level records count toward the total but must not
	// appear in Details (only info/warn/error are surfaced).
	resp := logsResp(
		struct {
			level string
			count int
		}{"info", 10},
		struct {
			level string
			count int
		}{"debug", 50},
		struct {
			level string
			count int
		}{"", 5},
	)
	sec := parseLogs(resp)
	if sec.Count != 65 {
		t.Errorf("all levels must count toward total, got %d want 65", sec.Count)
	}
	if strings.Contains(sec.Details, "debug") || strings.Contains(sec.Details, "none") {
		t.Errorf("unknown levels must not appear in Details: %q", sec.Details)
	}
}

func TestParseLogs_ZeroCountLevelOmittedFromDetails(t *testing.T) {
	resp := logsResp(
		struct {
			level string
			count int
		}{"info", 0},
		struct {
			level string
			count int
		}{"error", 3},
	)
	sec := parseLogs(resp)
	if sec.Count != 3 {
		t.Errorf("Count = %d, want 3", sec.Count)
	}
	if strings.Contains(sec.Details, "info") {
		t.Errorf("zero-count level must not appear in Details: %q", sec.Details)
	}
	if !strings.Contains(sec.Details, "3 error") {
		t.Errorf("Details = %q, want '3 error'", sec.Details)
	}
}

func TestParseLogs_CaseNormalized(t *testing.T) {
	// DQL may return levels in uppercase; they must normalize for matching.
	resp := logsResp(
		struct {
			level string
			count int
		}{"INFO", 7},
		struct {
			level string
			count int
		}{"WARN", 3},
	)
	sec := parseLogs(resp)
	if sec.Count != 10 {
		t.Errorf("Count = %d, want 10", sec.Count)
	}
	if !strings.Contains(sec.Details, "7 info") {
		t.Errorf("Details = %q, want '7 info'", sec.Details)
	}
	if !strings.Contains(sec.Details, "3 warn") {
		t.Errorf("Details = %q, want '3 warn'", sec.Details)
	}
}

// ── parseRequests ──────────────────────────────────────────────────────────

func TestParseRequests_NilResponse(t *testing.T) {
	sec := parseRequests(nil)
	if sec.Count != 0 || sec.Details != "" {
		t.Errorf("nil response must yield empty section, got count=%d details=%q", sec.Count, sec.Details)
	}
}

func TestParseRequests_EmptyRecords(t *testing.T) {
	sec := parseRequests(nil)
	if sec.Count != 0 {
		t.Errorf("empty records must yield Count=0, got %d", sec.Count)
	}
}

func TestParseRequests_SuccessAndFailed(t *testing.T) {
	sec := parseRequests([]map[string]interface{}{
		{"success": float64(95), "failed": float64(5)},
	})
	if sec.Count != 100 {
		t.Errorf("Count = %d, want 100", sec.Count)
	}
	if !strings.Contains(sec.Details, "95 successful") {
		t.Errorf("Details = %q, missing '95 successful'", sec.Details)
	}
	if !strings.Contains(sec.Details, "5 failed") {
		t.Errorf("Details = %q, missing '5 failed'", sec.Details)
	}
}

func TestParseRequests_AllSuccessful(t *testing.T) {
	sec := parseRequests([]map[string]interface{}{
		{"success": float64(50), "failed": float64(0)},
	})
	if sec.Count != 50 {
		t.Errorf("Count = %d, want 50", sec.Count)
	}
	if !strings.Contains(sec.Details, "0 failed") {
		t.Errorf("Details = %q, want '0 failed'", sec.Details)
	}
}

func TestParseRequests_ZeroTotalNoDetails(t *testing.T) {
	sec := parseRequests([]map[string]interface{}{
		{"success": float64(0), "failed": float64(0)},
	})
	if sec.Count != 0 {
		t.Errorf("Count = %d, want 0", sec.Count)
	}
	if sec.Details != "" {
		t.Errorf("Details should be empty for zero total, got %q", sec.Details)
	}
}

// ── renderSection (Status field) ──────────────────────────────────────────

func TestRenderSection_ShowsCountWhenPositive(t *testing.T) {
	var buf strings.Builder
	noop := color.New()
	linkFn := func(_, label string) string { return label }
	sec := watchSection{Count: 5, Details: "5 info"}
	renderSection(&buf, "Logs", sec, "https://example.com", noop, noop, noop, linkFn)
	out := buf.String()
	if !strings.Contains(out, "(5)") {
		t.Errorf("expected count '(5)' in output, got: %q", out)
	}
	if strings.Contains(out, "waiting") {
		t.Errorf("'waiting...' must not appear when count > 0, got: %q", out)
	}
}

func TestRenderSection_ShowsStatusDuringPhaseTransition(t *testing.T) {
	// When Count == 0 but Status is set (probe just fired or metrics catching up),
	// the status text must be shown instead of "waiting...".
	var buf strings.Builder
	noop := color.New()
	linkFn := func(_, label string) string { return label }
	sec := watchSection{Count: 0, Status: "Logs ingested"}
	renderSection(&buf, "Logs", sec, "https://example.com", noop, noop, noop, linkFn)
	out := buf.String()
	if !strings.Contains(out, "Logs ingested") {
		t.Errorf("expected Status text in output, got: %q", out)
	}
	if strings.Contains(out, "waiting") {
		t.Errorf("'waiting...' must not appear when Status is set, got: %q", out)
	}
}

func TestRenderSection_StatusBranchUsesLink(t *testing.T) {
	// The deep link must be applied to the section title in the Status branch,
	// matching the behaviour of the Count > 0 branch.
	var buf strings.Builder
	noop := color.New()
	var capturedURL string
	linkFn := func(url, label string) string {
		capturedURL = url
		return label
	}
	sec := watchSection{Count: 0, Status: "Logs ingested", Link: "/ui/apps/dynatrace.logs/"}
	renderSection(&buf, "Logs", sec, "https://example.com", noop, noop, noop, linkFn)
	if capturedURL != "https://example.com/ui/apps/dynatrace.logs/" {
		t.Errorf("linkFn called with %q, want full deep-link URL", capturedURL)
	}
}

func TestRenderSection_LinksDetailItems(t *testing.T) {
	var buf strings.Builder
	noop := color.New()
	var capturedURLs []string
	linkFn := func(url, label string) string {
		capturedURLs = append(capturedURLs, url)
		return label
	}
	sec := watchSection{
		Count: 2,
		Items: []watchDetail{
			{Label: "host-a", Link: "/host-a"},
			{Label: "host-b", Link: "/host-b"},
		},
		Details: "+1 more",
	}

	renderSection(&buf, "Hosts", sec, "https://example.com", noop, noop, noop, linkFn)
	out := buf.String()
	if !strings.Contains(out, "host-a, host-b, +1 more") {
		t.Fatalf("rendered details = %q", out)
	}
	if len(capturedURLs) != 2 || capturedURLs[0] != "https://example.com/host-a" || capturedURLs[1] != "https://example.com/host-b" {
		t.Fatalf("captured URLs = %#v", capturedURLs)
	}
}

func TestRenderWatchSections_Order(t *testing.T) {
	var buf strings.Builder
	noop := color.New()
	linkFn := func(_, label string) string { return label }
	state := watchState{
		Services:      watchSection{Count: 1},
		Hosts:         watchSection{Count: 1},
		Kubernetes:    watchSection{Count: 1},
		Cloud:         watchSection{Count: 1},
		Relationships: watchSection{Count: 1},
		Logs:          watchSection{Count: 1},
		Requests:      watchSection{Count: 1},
		Exceptions:    watchSection{Count: 1},
	}

	renderWatchSections(&buf, state, "https://example.com", noop, noop, noop, linkFn)
	out := buf.String()
	previousIndex := -1
	for _, section := range []string{" Services", " Hosts", " Kubernetes", " Cloud", " Relationships", " Logs", " Requests", " Exceptions"} {
		currentIndex := strings.Index(out, section)
		if currentIndex == -1 {
			t.Fatalf("section %q missing from output: %q", section, out)
		}
		if currentIndex <= previousIndex {
			t.Fatalf("section %q rendered out of order in output: %q", section, out)
		}
		previousIndex = currentIndex
	}
}

func TestRenderSection_ShowsWaitingWhenNoCountOrStatus(t *testing.T) {
	var buf strings.Builder
	noop := color.New()
	linkFn := func(_, label string) string { return label }
	sec := watchSection{}
	renderSection(&buf, "Logs", sec, "https://example.com", noop, noop, noop, linkFn)
	out := buf.String()
	if !strings.Contains(out, "waiting") {
		t.Errorf("expected 'waiting...' when no count and no status, got: %q", out)
	}
}

// ── trackWatchSignals ────────────────────────────────────────────────────────

func TestTrackWatchSignals_RecordsFirstAppearance(t *testing.T) {
	result := WatchSessionResult{FirstDataMs: make(map[string]int64)}
	watchStart := time.Now().Add(-5 * time.Second)

	trackWatchSignals(&result, watchStart, watchState{
		Services: watchSection{Count: 3},
		Hosts:    watchSection{Count: 1},
	})

	for _, sig := range []string{"svc", "hst"} {
		ms, ok := result.FirstDataMs[sig]
		if !ok {
			t.Errorf("signal %q not recorded", sig)
		}
		if ms <= 0 {
			t.Errorf("signal %q has non-positive ms: %d", sig, ms)
		}
	}
	if _, ok := result.FirstDataMs["k8s"]; ok {
		t.Error("signal k8s should not be recorded when count is 0")
	}
}

func TestTrackWatchSignals_DoesNotOverwriteExisting(t *testing.T) {
	result := WatchSessionResult{FirstDataMs: make(map[string]int64)}
	result.FirstDataMs["svc"] = 1234

	trackWatchSignals(&result, time.Now(), watchState{
		Services: watchSection{Count: 5},
	})

	if result.FirstDataMs["svc"] != 1234 {
		t.Errorf("existing timestamp overwritten: got %d, want 1234", result.FirstDataMs["svc"])
	}
}

func TestTrackWatchSignals_LogsDetectedViaStatus(t *testing.T) {
	result := WatchSessionResult{FirstDataMs: make(map[string]int64)}

	// Count is 0 but Status is set — probe phase transition before metrics pipeline catches up.
	trackWatchSignals(&result, time.Now(), watchState{
		Logs: watchSection{Count: 0, Status: "Logs ingested"},
	})

	if _, ok := result.FirstDataMs["log"]; !ok {
		t.Error("log signal not recorded when Status != \"\" and Count == 0")
	}
}

func TestTrackWatchSignals_RequestsDetectedViaStatus(t *testing.T) {
	result := WatchSessionResult{FirstDataMs: make(map[string]int64)}

	trackWatchSignals(&result, time.Now(), watchState{
		Requests: watchSection{Count: 0, Status: "Requests ingested"},
	})

	if _, ok := result.FirstDataMs["req"]; !ok {
		t.Error("req signal not recorded when Status != \"\" and Count == 0")
	}
}

func TestTrackWatchSignals_AllSignals(t *testing.T) {
	result := WatchSessionResult{FirstDataMs: make(map[string]int64)}

	trackWatchSignals(&result, time.Now(), watchState{
		Services:      watchSection{Count: 1},
		Hosts:         watchSection{Count: 1},
		Cloud:         watchSection{Count: 1},
		Kubernetes:    watchSection{Count: 1},
		Relationships: watchSection{Count: 1},
		Logs:          watchSection{Count: 1},
		Requests:      watchSection{Count: 1},
		Exceptions:    watchSection{Count: 1},
	})

	for _, sig := range []string{"svc", "hst", "cld", "k8s", "rel", "log", "req", "exc"} {
		if _, ok := result.FirstDataMs[sig]; !ok {
			t.Errorf("signal %q not recorded", sig)
		}
	}
}

// Signal timings are measured from session start, not from the "Y" continuation reset,
// so a signal first seen in a continued session reports its true age.
func TestTrackWatchSignals_MeasuresFromSessionStart(t *testing.T) {
	result := WatchSessionResult{FirstDataMs: make(map[string]int64)}
	sessionStart := time.Now().Add(-15 * time.Minute)

	trackWatchSignals(&result, sessionStart, watchState{Services: watchSection{Count: 1}})

	if ms := result.FirstDataMs["svc"]; ms <= 600_000 {
		t.Errorf("svc recorded %d ms, want > 600000 (measured from session start, not continuation)", ms)
	}
}

// A session that never starts watching (no platform token) must report nothing at all:
// the completion event is what marks a session as having ended cleanly, so emitting one
// here would invent a session that never ran.
func TestWatchIngest_NoTokenFiresNeitherCallback(t *testing.T) {
	var snapshots, completions int

	watchIngest(watchOptions{
		envURL:     "https://abc12345.example.com",
		from:       "now()-1h",
		onSnapshot: func(WatchSessionResult) { snapshots++ },
		onComplete: func(WatchSessionResult) { completions++ },
	})

	if snapshots != 0 || completions != 0 {
		t.Errorf("snapshots = %d, completions = %d; want 0 and 0", snapshots, completions)
	}
}

// ── snapshotEmitter ─────────────────────────────────────────────────────────

// A poll cycle that reports nothing new must not emit: the seen set did not grow.
func TestSnapshotEmitter_OnlyEmitsOnGrowth(t *testing.T) {
	var e snapshotEmitter

	if !e.due(1) {
		t.Error("due(1) on a fresh emitter = false, want true")
	}
	if e.due(1) {
		t.Error("due(1) again = true, want false — the seen set did not grow")
	}
	if !e.due(2) {
		t.Error("due(2) after due(1) = false, want true")
	}
	if e.due(2) {
		t.Error("due(2) again = true, want false")
	}
}

// Signal types that become visible in the same poll cycle share one event.
func TestSnapshotEmitter_CoalescesSameCycleSignals(t *testing.T) {
	result := WatchSessionResult{FirstDataMs: make(map[string]int64)}
	var e snapshotEmitter
	emissions := 0

	poll := func(state watchState) {
		trackWatchSignals(&result, time.Now(), state)
		if e.due(len(result.FirstDataMs)) {
			emissions++
		}
	}

	// Two previously unseen signal types arrive together.
	poll(watchState{Hosts: watchSection{Count: 1}, Services: watchSection{Count: 3}})
	if emissions != 1 {
		t.Errorf("emissions = %d after one cycle with two new signals, want 1", emissions)
	}
	if len(result.FirstDataMs) != 2 {
		t.Errorf("tracked %d signals, want 2", len(result.FirstDataMs))
	}

	// Same state again: nothing new, so nothing emitted.
	poll(watchState{Hosts: watchSection{Count: 1}, Services: watchSection{Count: 3}})
	if emissions != 1 {
		t.Errorf("emissions = %d after a repeat cycle, want 1", emissions)
	}

	// A third type appears: one more event.
	poll(watchState{Hosts: watchSection{Count: 1}, Services: watchSection{Count: 3}, Logs: watchSection{Count: 7}})
	if emissions != 2 {
		t.Errorf("emissions = %d after a third signal appeared, want 2", emissions)
	}
}

// ── watch loop: exit-on-data ────────────────────────────────────────────────

// newWatchLoopServer returns a DQL server whose hosts query returns one host from
// the poll number hostsFromPoll onward (1-based), and empty results otherwise.
// hostsFromPoll 0 never returns data. polls reports how many polls ran so far.
func newWatchLoopServer(t *testing.T, hostsFromPoll int) (server *httptest.Server, polls func() int) {
	t.Helper()
	var mu sync.Mutex
	count := 0
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Query string `json:"query"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode query payload: %v", err)
			return
		}
		records := []map[string]interface{}{}
		if strings.Contains(payload.Query, `fields id, name, type`) {
			mu.Lock()
			count++
			poll := count
			mu.Unlock()
			if hostsFromPoll > 0 && poll >= hostsFromPoll {
				records = append(records, map[string]interface{}{
					"id":   "HOST-51166F7740C48393",
					"name": "dt-host",
					"type": "HOST",
				})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]interface{}{
			"result": map[string]interface{}{"records": records},
		}); err != nil {
			t.Errorf("encode query response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server, func() int {
		mu.Lock()
		defer mu.Unlock()
		return count
	}
}

// shortenWatchTimings sets the poll interval and timeout for one test. The timeout
// is compared against elapsed time truncated to whole seconds, so it must be at
// least one second to let any poll run.
func shortenWatchTimings(t *testing.T, interval, timeout time.Duration) {
	t.Helper()
	oldInterval, oldTimeout := watchPollInterval, watchTimeout
	watchPollInterval, watchTimeout = interval, timeout
	t.Cleanup(func() { watchPollInterval, watchTimeout = oldInterval, oldTimeout })
}

// captureStdout runs fn with os.Stdout redirected to a pipe and returns what it
// wrote. The pipe also makes stdout a non-TTY for the watch loop. Tests using it
// must NOT call t.Parallel() because they mutate the process-global os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		var sb strings.Builder
		_, _ = io.Copy(&sb, r)
		done <- sb.String()
	}()
	defer func() {
		os.Stdout = old
		_ = r.Close()
	}()
	fn()
	_ = w.Close()
	return <-done
}

// lastWatchFrame returns the output from the start of the last rendered frame.
func lastWatchFrame(out string) string {
	if i := strings.LastIndex(out, "Watching for new data in Dynatrace"); i >= 0 {
		return out[i:]
	}
	return ""
}

func TestWatchIngest_ExitOnData_ExitsOnFirstPollWithData(t *testing.T) {
	// Arrange
	shortenWatchTimings(t, 10*time.Millisecond, time.Minute)
	server, polls := newWatchLoopServer(t, 1)
	var result WatchSessionResult

	// Act
	out := captureStdout(t, func() {
		result = watchIngest(watchOptions{envURL: server.URL, platformToken: "dt0s16.token", from: "now()-1h", exitOnData: true})
	})

	// Assert
	if result.ExitReason != "first_data" {
		t.Errorf("ExitReason = %q, want %q", result.ExitReason, "first_data")
	}
	if _, ok := result.FirstDataMs["hst"]; !ok {
		t.Errorf("FirstDataMs = %v, want an entry for hst", result.FirstDataMs)
	}
	if got := polls(); got != 1 {
		t.Errorf("polls = %d, want 1", got)
	}
	frame := lastWatchFrame(out)
	if frame == "" {
		t.Fatalf("no frame rendered; output: %q", out)
	}
	if strings.Contains(frame, "Press Enter") {
		t.Errorf("final frame contains the Press Enter hint: %q", frame)
	}
	if !strings.Contains(frame, "Dynatrace QuickStart") {
		t.Errorf("final frame is missing the QuickStart link: %q", frame)
	}
}

func TestWatchIngest_ExitOnData_ExitsWhenDataArrivesOnLaterPoll(t *testing.T) {
	// Arrange
	shortenWatchTimings(t, 10*time.Millisecond, time.Minute)
	server, polls := newWatchLoopServer(t, 2)
	var result WatchSessionResult

	// Act
	out := captureStdout(t, func() {
		result = watchIngest(watchOptions{envURL: server.URL, platformToken: "dt0s16.token", from: "now()-1h", exitOnData: true})
	})

	// Assert
	if result.ExitReason != "first_data" {
		t.Errorf("ExitReason = %q, want %q", result.ExitReason, "first_data")
	}
	if got := polls(); got != 2 {
		t.Errorf("polls = %d, want 2", got)
	}
	if !strings.Contains(out, "Press Enter") {
		t.Errorf("waiting frame before the data is missing the Press Enter hint: %q", out)
	}
	if strings.Contains(lastWatchFrame(out), "Press Enter") {
		t.Errorf("final frame contains the Press Enter hint: %q", lastWatchFrame(out))
	}
}

func TestWatchIngest_ExitOnData_SnapshotSentBeforeReturn(t *testing.T) {
	// Arrange
	shortenWatchTimings(t, 10*time.Millisecond, time.Minute)
	server, _ := newWatchLoopServer(t, 1)
	var mu sync.Mutex
	var events []string
	var snapshot WatchSessionResult
	onSnapshot := func(r WatchSessionResult) {
		// Slow enough that a snapshot sent from a goroutine would land after
		// watchIngest returned, which is the race this test guards against.
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		defer mu.Unlock()
		events = append(events, "snapshot")
		snapshot = r
	}
	onComplete := func(WatchSessionResult) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, "complete")
	}

	// Act
	captureStdout(t, func() {
		watchIngest(watchOptions{envURL: server.URL, platformToken: "dt0s16.token", from: "now()-1h", exitOnData: true, onSnapshot: onSnapshot, onComplete: onComplete})
	})

	// Assert
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(events, ",") != "snapshot,complete" {
		t.Errorf("events by the time watchIngest returned = %v, want [snapshot complete]", events)
	}
	if _, ok := snapshot.FirstDataMs["hst"]; !ok {
		t.Errorf("snapshot FirstDataMs = %v, want an entry for hst", snapshot.FirstDataMs)
	}
}

func TestWatchIngest_ExitOnData_TimeoutWithoutData(t *testing.T) {
	// Arrange
	shortenWatchTimings(t, 50*time.Millisecond, time.Second)
	server, _ := newWatchLoopServer(t, 0)
	var mu sync.Mutex
	snapshots := 0
	onSnapshot := func(WatchSessionResult) {
		mu.Lock()
		defer mu.Unlock()
		snapshots++
	}
	var result WatchSessionResult

	// Act
	out := captureStdout(t, func() {
		result = watchIngest(watchOptions{envURL: server.URL, platformToken: "dt0s16.token", from: "now()-1h", exitOnData: true, onSnapshot: onSnapshot})
	})

	// Assert
	if result.ExitReason != "timeout" {
		t.Errorf("ExitReason = %q, want %q", result.ExitReason, "timeout")
	}
	if strings.Contains(out, "Continue watching?") {
		t.Errorf("output contains the continue prompt: %q", out)
	}
	mu.Lock()
	defer mu.Unlock()
	if snapshots != 0 {
		t.Errorf("snapshots = %d, want 0", snapshots)
	}
}

func TestWatchIngest_NoExitOnData_KeepsPollingAfterData(t *testing.T) {
	// Arrange
	shortenWatchTimings(t, 50*time.Millisecond, time.Second)
	server, polls := newWatchLoopServer(t, 1)
	var result WatchSessionResult

	// Act
	out := captureStdout(t, func() {
		result = watchIngest(watchOptions{envURL: server.URL, platformToken: "dt0s16.token", from: "now()-1h"})
	})

	// Assert
	if result.ExitReason != "timeout" {
		t.Errorf("ExitReason = %q, want %q", result.ExitReason, "timeout")
	}
	if got := polls(); got < 3 {
		t.Errorf("polls = %d, want at least 3: the watch must keep polling after data arrives", got)
	}
	if !strings.Contains(lastWatchFrame(out), "Press Enter") {
		t.Errorf("last frame is missing the Press Enter hint: %q", lastWatchFrame(out))
	}
}

func TestRenderFollowUpFooter_Language(t *testing.T) {
	// Arrange
	var buf strings.Builder
	linkFn := func(_, label string) string { return label }
	followUp := FollowUp{Title: "Instrument your Ruby app", URL: "https://dt-url.net/otel-ruby"}

	// Act
	renderFollowUpFooter(&buf, followUp, color.New(), linkFn)

	// Assert
	want := " 👉 Instrument your Ruby app\n    → https://dt-url.net/otel-ruby\n"
	if buf.String() != want {
		t.Errorf("footer = %q, want %q", buf.String(), want)
	}
}

func TestRenderFollowUpFooter_Runtime(t *testing.T) {
	// Arrange
	var buf strings.Builder
	linkFn := func(_, label string) string { return label }
	followUp := FollowUp{Title: "Finish instrumenting your Go app", URL: "https://dt-url.net/otel-go"}

	// Act
	renderFollowUpFooter(&buf, followUp, color.New(), linkFn)

	// Assert
	want := " 👉 Finish instrumenting your Go app\n    → https://dt-url.net/otel-go\n"
	if buf.String() != want {
		t.Errorf("footer = %q, want %q", buf.String(), want)
	}
}

func TestRenderFollowUpFooter_Zero(t *testing.T) {
	// Arrange
	var buf strings.Builder
	linkFn := func(_, label string) string { return label }

	// Act
	renderFollowUpFooter(&buf, FollowUp{}, color.New(), linkFn)

	// Assert
	if buf.Len() != 0 {
		t.Errorf("footer without a follow-up = %q, want empty", buf.String())
	}
}

func TestWatchIngest_FollowUpBeforeQuickStart(t *testing.T) {
	// Arrange
	shortenWatchTimings(t, 10*time.Millisecond, time.Minute)
	server, _ := newWatchLoopServer(t, 1)
	followUp := FollowUp{Title: "Finish instrumenting your .NET app", URL: "https://dt-url.net/otel-dotnet"}

	// Act
	out := captureStdout(t, func() {
		watchIngest(watchOptions{envURL: server.URL, platformToken: "dt0s16.token", from: "now()-1h", exitOnData: true, followUp: followUp})
	})

	// Assert
	frame := lastWatchFrame(out)
	titleAt := strings.Index(frame, "Finish instrumenting your .NET app")
	linkAt := strings.Index(frame, "https://dt-url.net/otel-dotnet")
	quickStartAt := strings.Index(frame, "Dynatrace QuickStart")
	if titleAt < 0 || linkAt < 0 || quickStartAt < 0 {
		t.Fatalf("final frame is missing the follow-up or the QuickStart line: %q", frame)
	}
	if titleAt > linkAt || linkAt > quickStartAt {
		t.Errorf("follow-up lines must come before the QuickStart line: %q", frame)
	}
}
