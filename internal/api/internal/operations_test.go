package internal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gemini-web-runtime/internal/domain"
)

func TestOperationalRoutesExposeOnlyCanonicalRedactedSummaries(t *testing.T) {
	service, _ := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path       string
		wantStatus int
	}{
		{path: canonicalModelsPath, wantStatus: http.StatusOK},
		{path: canonicalAccountsPath, wantStatus: http.StatusOK},
		{path: canonicalHealthLivePath, wantStatus: http.StatusOK},
		{path: canonicalHealthReadyPath, wantStatus: http.StatusOK},
		{path: canonicalHealthProvidersPath, wantStatus: http.StatusOK},
	} {
		t.Run(tc.path, func(t *testing.T) {
			writer := httptest.NewRecorder()
			routes.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if writer.Code != tc.wantStatus {
				t.Fatalf("status = %d, body=%s", writer.Code, writer.Body.String())
			}
			body := writer.Body.String()
			if !strings.Contains(body, `"engine":"gemini_web_reverse"`) || strings.Contains(body, "test-session") || strings.Contains(body, "fixture-xsrf") || strings.Contains(body, "fixture-build") {
				t.Fatalf("operational response leaked or missed fixed engine: %s", body)
			}
		})
	}

	writer := httptest.NewRecorder()
	routes.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, canonicalModelsPath, nil))
	var models modelsResponse
	if err := json.Unmarshal(writer.Body.Bytes(), &models); err != nil {
		t.Fatal(err)
	}
	if len(models.Models) != 1 || models.Models[0].ID != "gemini-fixture" || models.Models[0].AccountID != "primary" {
		t.Fatalf("models response = %#v", models)
	}

	writer = httptest.NewRecorder()
	routes.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, canonicalAccountsPath, nil))
	var accounts accountsResponse
	if err := json.Unmarshal(writer.Body.Bytes(), &accounts); err != nil {
		t.Fatal(err)
	}
	if len(accounts.Accounts) != 1 || accounts.Accounts[0].ID != "primary" || accounts.Accounts[0].Status != domain.AccountReady {
		t.Fatalf("accounts response = %#v", accounts)
	}
}

func TestOperationalRoutesUseOnlyExactMethodsAndInternalPaths(t *testing.T) {
	service, _ := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{method: http.MethodPost, path: canonicalModelsPath, want: http.StatusMethodNotAllowed},
		{method: http.MethodGet, path: canonicalAdminAccountPrefix + "primary" + canonicalAdminRefreshSuffix, want: http.StatusMethodNotAllowed},
		{method: http.MethodGet, path: canonicalAdminAccountPrefix + "temp-client" + canonicalAdminTemporaryCredentialSuffix, want: http.StatusMethodNotAllowed},
		{method: http.MethodGet, path: "/v1/models", want: http.StatusNotFound},
		{method: http.MethodGet, path: canonicalAdminAccountPrefix + "primary/other" + canonicalAdminRefreshSuffix, want: http.StatusNotFound},
	} {
		writer := httptest.NewRecorder()
		routes.ServeHTTP(writer, httptest.NewRequest(tc.method, tc.path, nil))
		if writer.Code != tc.want {
			t.Fatalf("%s %s status = %d, want %d", tc.method, tc.path, writer.Code, tc.want)
		}
	}
}

func TestAdminRoutesCallOnlySameRuntimeAccountAndRejectBodies(t *testing.T) {
	service, _ := testAPIRuntimeService(t)
	routes, err := NewRoutes(service)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path   string
		status string
	}{
		{path: canonicalAdminAccountPrefix + "primary" + canonicalAdminRefreshSuffix, status: "refresh_completed"},
		{path: canonicalAdminAccountPrefix + "primary" + canonicalAdminReloadSuffix, status: "credentials_reloaded"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			writer := httptest.NewRecorder()
			routes.ServeHTTP(writer, httptest.NewRequest(http.MethodPost, tc.path, nil))
			if writer.Code != http.StatusAccepted {
				t.Fatalf("status = %d, body=%s", writer.Code, writer.Body.String())
			}
			var response adminActionResponse
			if err := json.Unmarshal(writer.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.AccountID != "primary" || response.Engine != domain.EngineGeminiWebReverse || response.Status != tc.status {
				t.Fatalf("response = %#v", response)
			}
		})
	}

	writer := httptest.NewRecorder()
	routes.ServeHTTP(writer, httptest.NewRequest(http.MethodPost, canonicalAdminAccountPrefix+"primary"+canonicalAdminRefreshSuffix, strings.NewReader(`{"account_id":"other"}`)))
	if writer.Code != http.StatusBadRequest {
		t.Fatalf("admin body status = %d, want %d", writer.Code, http.StatusBadRequest)
	}

	writer = httptest.NewRecorder()
	routes.ServeHTTP(writer, httptest.NewRequest(http.MethodPost, canonicalAdminAccountPrefix+"missing"+canonicalAdminRefreshSuffix, nil))
	if writer.Code != http.StatusServiceUnavailable {
		t.Fatalf("unknown account status = %d, body=%s", writer.Code, writer.Body.String())
	}
}
