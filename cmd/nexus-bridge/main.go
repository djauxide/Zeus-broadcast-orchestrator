package main

import (
	"context"
	"crypto/tls"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	zeusv1 "github.com/zeus-broadcast/zeus-kernel/api/v1alpha1"
	"github.com/zeus-broadcast/zeus-kernel/internal/nexusbridge"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"k8s.io/client-go/rest"
)

func requiredEnv(name string) string {
	value := os.Getenv(name)
	if value == "" {
		log.Fatalf("%s must be configured", name)
	}
	return value
}

func main() {
	addr := os.Getenv("NEXUS_BRIDGE_LISTEN_ADDR")
	if addr == "" {
		addr = ":8443"
	}
	token := requiredEnv("NEXUS_BRIDGE_TOKEN")
	if len(token) < 32 {
		log.Fatal("NEXUS_BRIDGE_TOKEN must contain at least 32 characters")
	}
	namespace := requiredEnv("NEXUS_BRIDGE_NAMESPACE")
	certFile := requiredEnv("NEXUS_BRIDGE_TLS_CERT_FILE")
	keyFile := requiredEnv("NEXUS_BRIDGE_TLS_KEY_FILE")

	config, err := rest.InClusterConfig()
	if err != nil {
		log.Fatalf("load in-cluster Kubernetes configuration: %v", err)
	}
	scheme := runtime.NewScheme()
	if err := zeusv1.AddToScheme(scheme); err != nil {
		log.Fatalf("register Zeus API types: %v", err)
	}
	kube, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		log.Fatalf("create read-only Kubernetes client: %v", err)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           nexusbridge.NewHandler(kube, token, namespace),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("NEXUS read-only bridge listening on %s for namespace %s", addr, namespace)
		if err := server.ListenAndServeTLS(certFile, keyFile); err != nil && err != http.ErrServerClosed {
			log.Fatalf("NEXUS bridge server failed: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("NEXUS bridge shutdown: %v", err)
	}
}
