package deployment

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerRuntimeIsHardened(t *testing.T) {
	dockerfile := deploymentFile(t, "Dockerfile")
	for _, required := range []string{
		"FROM golang:1.26-alpine AS build",
		"FROM alpine:3.22",
		"USER 10001:10001",
		"ENV GOTRACEBACK=none",
		"HEALTHCHECK",
		"/internal/v1/health/live",
		"-trimpath",
		"-buildvcs=false",
	} {
		assertContains(t, dockerfile, required)
	}

	dockerignore := deploymentFile(t, ".dockerignore")
	for _, required := range []string{
		".git",
		"references",
		"docs",
		"tests",
		"*.json",
		"credentials*.json",
		"*.pem",
		"*.key",
	} {
		assertContains(t, dockerignore, required)
	}
}

func TestComposeKeepsRuntimePrivateAndSecretMounted(t *testing.T) {
	compose := deploymentFile(t, "compose.yml")
	for _, required := range []string{
		"read_only: true",
		"user: \"10001:10001\"",
		"cap_drop:",
		"- ALL",
		"no-new-privileges:true",
		"pids_limit: 128",
		"tmpfs:",
		"/tmp:uid=10001,gid=10001,mode=1770",
		"secrets:",
		"runtime-inference-token",
		"runtime-admin-token",
		"gemini-primary-credential",
		"runtime-private:",
		"internal: true",
		"controlled-egress:",
		"external: true",
		"memory: 512M",
		"pids: 128",
	} {
		assertContains(t, compose, required)
	}
	assertNotContains(t, compose, "\n    ports:")
}

func TestKubernetesRuntimeIsPrivateAndSingleShard(t *testing.T) {
	deployment := deploymentFile(t, "deploy", "kubernetes", "deployment.yaml")
	for _, required := range []string{
		"replicas: 1",
		"type: Recreate",
		"gwr.openai/account-shard: primary",
		"automountServiceAccountToken: false",
		"runAsNonRoot: true",
		"runAsUser: 10001",
		"allowPrivilegeEscalation: false",
		"readOnlyRootFilesystem: true",
		"drop:",
		"- ALL",
		"type: RuntimeDefault",
		"medium: Memory",
		"livenessProbe:",
		"readinessProbe:",
		"defaultMode: 0440",
		"image: gemini-web-runtime",
	} {
		assertContains(t, deployment, required)
	}
	assertNotContains(t, deployment, "registry.example.invalid")

	service := deploymentFile(t, "deploy", "kubernetes", "service.yaml")
	assertContains(t, service, "type: ClusterIP")
	assertNotContains(t, service, "type: LoadBalancer")
	assertNotContains(t, service, "type: NodePort")

	pdb := deploymentFile(t, "deploy", "kubernetes", "pod-disruption-budget.yaml")
	assertContains(t, pdb, "minAvailable: 1")
}

func TestNetworkPoliciesDenyByDefaultAndAllowOnlyReverseRuntimePath(t *testing.T) {
	policy := deploymentFile(t, "deploy", "kubernetes", "network-policy.yaml")
	for _, required := range []string{
		"name: gemini-web-runtime-default-deny",
		"- Ingress",
		"- Egress",
		"name: gemini-web-runtime-ingress-from-runtime-clients",
		"gwr.openai/role: runtime-client",
		"port: 4982",
		"kind: CiliumNetworkPolicy",
		"toFQDNs:",
		"port: \"443\"",
		"protocol: TCP",
	} {
		assertContains(t, policy, required)
	}
	for _, host := range reverseRuntimeHosts {
		assertContains(t, policy, host)
	}
	for _, forbidden := range []string{
		"generativelanguage.googleapis.com",
		"aiplatform.googleapis.com",
		"toEntities:",
		"matchPattern: \"*\"",
	} {
		assertNotContains(t, policy, forbidden)
	}

	backendPolicy := deploymentFile(t, "deploy", "kubernetes", "backend-network-policy.yaml")
	for _, required := range []string{
		"gwr.openai/egress-profile: runtime-only",
		"kubernetes.io/metadata.name: gemini-runtime",
		"port: 4982",
		"kubernetes.io/metadata.name: kube-system",
		"port: 53",
	} {
		assertContains(t, backendPolicy, required)
	}
	for _, host := range reverseRuntimeHosts {
		assertNotContains(t, backendPolicy, host)
	}
}

func TestDeploymentRunbooksStateRequiredEgressAndScalingControls(t *testing.T) {
	dockerReadme := deploymentFile(t, "deploy", "docker", "README.md")
	for _, required := range []string{
		"controlled-egress network is a mandatory platform control",
		"do not publish the runtime port",
		"scaling requires mutually exclusive account shards",
	} {
		assertContains(t, dockerReadme, required)
	}

	kubernetesReadme := deploymentFile(t, "deploy", "kubernetes", "README.md")
	for _, required := range []string{
		"intentionally fail-closed",
		"Cilium with DNS proxy",
		"distributed lease",
		"no direct Gemini Web",
		"Mandatory release image injection",
		"GWR_RELEASE_IMAGE_DIGEST",
		"@sha256:",
	} {
		assertContains(t, kubernetesReadme, required)
	}

	kustomization := deploymentFile(t, "deploy", "kubernetes", "kustomization.yaml")
	for _, required := range []string{
		"images:",
		"name: gemini-web-runtime",
		"kustomize edit set image",
	} {
		assertContains(t, kustomization, required)
	}
}

var reverseRuntimeHosts = []string{
	"gemini.google.com",
	"accounts.google.com",
	"content-push.googleapis.com",
	"lh3.googleusercontent.com",
	"work.fife.usercontent.google.com",
}

func deploymentFile(t *testing.T, elements ...string) string {
	t.Helper()
	path := filepath.Join(append([]string{deploymentProjectRoot(t)}, elements...)...)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	return string(data)
}

func deploymentProjectRoot(t *testing.T) string {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("could not find project root")
		}
		current = parent
	}
}

func assertContains(t *testing.T, value, expected string) {
	t.Helper()
	if !strings.Contains(value, expected) {
		t.Errorf("missing %q", expected)
	}
}

func assertNotContains(t *testing.T, value, unexpected string) {
	t.Helper()
	if strings.Contains(value, unexpected) {
		t.Errorf("unexpected %q", unexpected)
	}
}
