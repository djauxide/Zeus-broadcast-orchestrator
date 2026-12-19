package nexusbridge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	zeusv1 "github.com/zeus-broadcast/zeus-kernel/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := zeusv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	runbook := &zeusv1.ZeusRunbook{
		ObjectMeta: metav1.ObjectMeta{Name: "ob26-live", Namespace: "broadcast"},
		Spec: zeusv1.ZeusRunbookSpec{EventClass: "sports", NAPs: []zeusv1.NAPPlacement{{Name: "replay-a", NAP: "replay-nap"}}},
		Status: zeusv1.ZeusRunbookStatus{Phase: "Live", ActiveNAPs: []string{"replay-a"}},
	}
	nap := &zeusv1.ZeusApplicationPackage{
		ObjectMeta: metav1.ObjectMeta{Name: "replay-nap", Namespace: "broadcast"},
		Spec: zeusv1.ZeusApplicationPackageSpec{NMOS: zeusv1.NMOSSpec{IS04: true, IS05: true, Transport: "urn:x-nmos:transport:rtp"}},
		Status: zeusv1.ZeusApplicationPackageStatus{Phase: "Validated", ObservedGen: 1},
	}
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(runbook, nap).Build()
	return NewHandler(kube, "test-bridge-token", "broadcast")
}

func TestRequiresBearerToken(t *testing.T) {
	handler := testHandler(t)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/runbooks", nil))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", response.Code)
	}
}

func TestListsRunbooksReadOnly(t *testing.T) {
	handler := testHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/v1/runbooks", nil)
	request.Header.Set("Authorization", "Bearer test-bridge-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", response.Code, response.Body.String())
	}
	var body struct {
		Count int ` + "`" + `json:"count"` + "`" + `
		Items []struct {
			Name string ` + "`" + `json:"name"` + "`" + `
			Phase string ` + "`" + `json:"phase"` + "`" + `
			EventClass string ` + "`" + `json:"eventClass"` + "`" + `
		} ` + "`" + `json:"items"` + "`" + `
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Count != 1 || body.Items[0].Name != "ob26-live" || body.Items[0].Phase != "Live" {
		t.Fatalf("unexpected runbook response: %+v", body)
	}
}

func TestCapabilitiesNeverExposeWriteAccess(t *testing.T) {
	handler := testHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	request.Header.Set("Authorization", "Bearer test-bridge-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}
	var body struct {
		ReadOnly bool ` + "`" + `json:"readOnly"` + "`" + `
		Capabilities []struct {
			ID string ` + "`" + `json:"id"` + "`" + `
			Available bool ` + "`" + `json:"available"` + "`" + `
		} ` + "`" + `json:"capabilities"` + "`" + `
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.ReadOnly {
		t.Fatal("bridge must declare readOnly")
	}
	for _, capability := range body.Capabilities {
		if capability.ID == "route.write" || capability.ID == "hardware.control" || capability.ID == "kubernetes.mutate" {
			if capability.Available {
				t.Fatalf("write capability %q must remain unavailable", capability.ID)
			}
		}
	}
}

func TestRejectsMutationMethod(t *testing.T) {
	handler := testHandler(t)
	request := httptest.NewRequest(http.MethodPost, "/v1/runbooks", nil)
	request.Header.Set("Authorization", "Bearer test-bridge-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", response.Code)
	}
}
