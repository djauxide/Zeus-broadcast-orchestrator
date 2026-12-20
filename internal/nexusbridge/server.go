package nexusbridge

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"time"

	zeusv1 "github.com/zeus-broadcast/zeus-kernel/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Handler exposes a deliberately read-only, namespace-scoped view of Zeus state
// for the NEXUS control plane. It never creates, patches or deletes Kubernetes resources.
type Handler struct {
	client    client.Client
	token     string
	namespace string
}

func NewHandler(kube client.Client, token, namespace string) http.Handler {
	h := &Handler{client: kube, token: token, namespace: namespace}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", h.health)
	mux.HandleFunc("GET /v1/capabilities", h.capabilities)
	mux.HandleFunc("GET /v1/runbooks", h.runbooks)
	mux.HandleFunc("GET /v1/application-packages", h.applicationPackages)
	return h.authenticate(mux)
}

func (h *Handler) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		provided := r.Header.Get("Authorization")
		expected := "Bearer " + h.token
		if h.token == "" || len(provided) != len(expected) ||
			subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	var list zeusv1.ZeusRunbookList
	if err := h.client.List(ctx, &list, client.InNamespace(h.namespace)); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"service": "zeus-nexus-readonly-bridge",
			"status": "degraded",
			"namespace": h.namespace,
			"readOnly": true,
			"message": "Kubernetes API read check failed",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service": "zeus-nexus-readonly-bridge",
		"status": "ready",
		"namespace": h.namespace,
		"runbooksVisible": len(list.Items),
		"readOnly": true,
		"observedAt": time.Now().UTC(),
	})
}

func (h *Handler) capabilities(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"capabilities": []map[string]any{
			{"id": "runbooks.read", "available": true},
			{"id": "applicationPackages.read", "available": true},
			{"id": "mediaInventory.read", "available": false, "reason": "NMOS inventory is provided by the registry adapter, not Kubernetes CRDs"},
			{"id": "route.write", "available": false, "reason": "read-only bridge"},
			{"id": "hardware.control", "available": false, "reason": "read-only bridge"},
			{"id": "kubernetes.mutate", "available": false, "reason": "read-only bridge"},
		},
		"readOnly": true,
	})
}

type conditionView struct {
	Type               string      ` + "`" + `json:"type"` + "`" + `
	Status             string      ` + "`" + `json:"status"` + "`" + `
	Reason             string      ` + "`" + `json:"reason,omitempty"` + "`" + `
	Message            string      ` + "`" + `json:"message,omitempty"` + "`" + `
	LastTransitionTime metav1.Time ` + "`" + `json:"lastTransitionTime,omitempty"` + "`" + `
}

func mapConditions(conditions []metav1.Condition) []conditionView {
	out := make([]conditionView, 0, len(conditions))
	for _, condition := range conditions {
		out = append(out, conditionView{
			Type: condition.Type,
			Status: string(condition.Status),
			Reason: condition.Reason,
			Message: condition.Message,
			LastTransitionTime: condition.LastTransitionTime,
		})
	}
	return out
}

func (h *Handler) runbooks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var list zeusv1.ZeusRunbookList
	if err := h.client.List(ctx, &list, client.InNamespace(h.namespace)); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unable to read Zeus runbooks"})
		return
	}

	items := make([]map[string]any, 0, len(list.Items))
	for _, item := range list.Items {
		placements := make([]map[string]string, 0, len(item.Spec.NAPs))
		for _, placement := range item.Spec.NAPs {
			placements = append(placements, map[string]string{"name": placement.Name, "nap": placement.NAP})
		}
		items = append(items, map[string]any{
			"name": item.Name,
			"namespace": item.Namespace,
			"uid": string(item.UID),
			"generation": item.Generation,
			"eventClass": item.Spec.EventClass,
			"placements": placements,
			"phase": item.Status.Phase,
			"activeNAPs": item.Status.ActiveNAPs,
			"pathHealth": item.Status.PathHealth,
			"conditions": mapConditions(item.Status.Conditions),
			"suggestedAction": item.Status.SuggestedAction,
			"observedAt": time.Now().UTC(),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"namespace": h.namespace,
		"items": items,
		"count": len(items),
	})
}

func (h *Handler) applicationPackages(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var list zeusv1.ZeusApplicationPackageList
	if err := h.client.List(ctx, &list, client.InNamespace(h.namespace)); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unable to read Zeus application packages"})
		return
	}

	items := make([]map[string]any, 0, len(list.Items))
	for _, item := range list.Items {
		items = append(items, map[string]any{
			"name": item.Name,
			"namespace": item.Namespace,
			"uid": string(item.UID),
			"generation": item.Generation,
			"observedGeneration": item.Status.ObservedGen,
			"phase": item.Status.Phase,
			"conditions": mapConditions(item.Status.Conditions),
			"nmos": map[string]any{
				"is04": item.Spec.NMOS.IS04,
				"is05": item.Spec.NMOS.IS05,
				"transport": item.Spec.NMOS.Transport,
			},
			"routingProvider": item.Spec.Routing.Provider,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"namespace": h.namespace,
		"items": items,
		"count": len(items),
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
