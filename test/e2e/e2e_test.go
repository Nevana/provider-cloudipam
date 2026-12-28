//go:build e2e

/*
Copyright 2026 The provider-cloudipam Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package e2e runs the provider binary against a real Kubernetes API server
// (envtest) and a real cloudipam, and drives a full hierarchy through
// create, update and delete. Run it with `make e2e`; it needs
// CLOUDIPAM_URL and CLOUDIPAM_TOKEN (a super admin token of a disposable
// server) and KUBEBUILDER_ASSETS.
package e2e

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/Nevana/provider-cloudipam/apis"
	adminv1alpha1 "github.com/Nevana/provider-cloudipam/apis/admin/v1alpha1"
	catalogv1alpha1 "github.com/Nevana/provider-cloudipam/apis/catalog/v1alpha1"
	iamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/iam/v1alpha1"
	ipamv1alpha1 "github.com/Nevana/provider-cloudipam/apis/ipam/v1alpha1"
	apisv1alpha1 "github.com/Nevana/provider-cloudipam/apis/v1alpha1"
	"github.com/Nevana/provider-cloudipam/internal/clients/cloudipam"
)

const ns = "e2e"

func ptr[T any](v T) *T { return &v }

func TestProvider(t *testing.T) {
	url, token := os.Getenv("CLOUDIPAM_URL"), os.Getenv("CLOUDIPAM_TOKEN")
	if url == "" || token == "" || os.Getenv("KUBEBUILDER_ASSETS") == "" {
		t.Skip("set CLOUDIPAM_URL, CLOUDIPAM_TOKEN and KUBEBUILDER_ASSETS (make e2e)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	env := &envtest.Environment{CRDDirectoryPaths: []string{filepath.Join("..", "..", "package", "crds")}, ErrorIfCRDPathMissing: true}
	cfg, err := env.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = env.Stop() }()
	user, err := env.AddUser(envtest.User{Name: "provider", Groups: []string{"system:masters"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	kubeconfig, err := user.KubeConfig()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kubeconfig"), kubeconfig, 0o600); err != nil {
		t.Fatal(err)
	}

	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = apis.AddToScheme(scheme)
	kube, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		t.Fatal(err)
	}

	// The provider under test, built from this checkout.
	bin := filepath.Join(dir, "provider")
	if out, err := exec.CommandContext(ctx, "go", "build", "-o", bin, "../../cmd/provider").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	logDir := dir
	if d := os.Getenv("E2E_LOG_DIR"); d != "" { // keep the provider log, for CI artifacts
		logDir = d
	}
	logFile, _ := os.Create(filepath.Join(logDir, "provider.log"))
	cmd := exec.CommandContext(ctx, bin, "--poll=5s", "--debug")
	cmd.Env = append(os.Environ(), "KUBECONFIG="+filepath.Join(dir, "kubeconfig"))
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			b, _ := os.ReadFile(logFile.Name())
			lines := strings.Split(string(b), "\n")
			t.Logf("provider log (last 60 lines):\n%s", strings.Join(lines[max(0, len(lines)-60):], "\n"))
		}
	}()

	suffix := fmt.Sprintf("%d", time.Now().Unix()%100000)
	must := func(o client.Object) {
		t.Helper()
		if err := kube.Create(ctx, o); err != nil {
			t.Fatalf("create %T: %v", o, err)
		}
	}
	must(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}})
	must(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "ipam-token"}, StringData: map[string]string{"token": token}})
	must(&apisv1alpha1.ProviderConfig{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "default"}, Spec: apisv1alpha1.ProviderConfigSpec{
		URL: url, Credentials: apisv1alpha1.ProviderCredentials{Source: xpv2.CredentialsSourceSecret, CommonCredentialSelectors: xpv2.CommonCredentialSelectors{
			SecretRef: &xpv2.SecretKeySelector{SecretReference: xpv2.SecretReference{Namespace: ns, Name: "ipam-token"}, Key: "token"}}}}})
	pc := &xpv2.ProviderConfigReference{Kind: "ProviderConfig", Name: "default"}
	mrSpec := func() xpv2.ManagedResourceSpec { return xpv2.ManagedResourceSpec{ProviderConfigReference: pc} }
	ref := func(name string) *xpv2.NamespacedReference { return &xpv2.NamespacedReference{Name: name} }

	// The built-in aws hyperscaler, observed only: deleting the object must leave it alone.
	aws := &catalogv1alpha1.Hyperscaler{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "aws"}, Spec: catalogv1alpha1.HyperscalerSpec{
		ManagedResourceSpec: xpv2.ManagedResourceSpec{ProviderConfigReference: pc, ManagementPolicies: xpv2.ManagementPolicies{xpv2.ManagementActionObserve}}}}
	stageType := &catalogv1alpha1.StageType{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "e2e-" + suffix}, Spec: catalogv1alpha1.StageTypeSpec{
		ManagedResourceSpec: mrSpec(), ForProvider: catalogv1alpha1.StageTypeParameters{CatalogEntryParameters: catalogv1alpha1.CatalogEntryParameters{
			DisplayName: ptr("E2E " + suffix)}}}}
	org := &ipamv1alpha1.Org{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "org"}, Spec: ipamv1alpha1.OrgSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: ipamv1alpha1.OrgParameters{Name: ptr("e2e-" + suffix + ".example"), HyperscalerRef: ref("aws"), RecursiveDelete: ptr(true),
			Labels: map[string]string{"suite": "e2e"}}}}
	block := &ipamv1alpha1.Block{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "block"}, Spec: ipamv1alpha1.BlockSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: ipamv1alpha1.BlockParameters{OrgIDRef: ref("org"), Name: ptr("main"), CIDR: ptr("10.0.0.0/8"), DeletionProtection: ptr(false)}}}
	stage := &ipamv1alpha1.Stage{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "stage"}, Spec: ipamv1alpha1.StageSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: ipamv1alpha1.StageParameters{BlockIDRef: ref("block"), StageTypeRef: ref(stageType.Name), PrefixLength: ptr[int64](16)}}}
	subnet := &ipamv1alpha1.Subnetwork{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "subnet"}, Spec: ipamv1alpha1.SubnetworkSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: ipamv1alpha1.SubnetworkParameters{StageIDRef: ref("stage"), Name: ptr("app"), SubnetType: ptr("internal"), PrefixLength: ptr[int64](24),
			Region: ptr("eu-central-1")}}}
	secondary := &ipamv1alpha1.SecondaryRange{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "pods"}, Spec: ipamv1alpha1.SecondaryRangeSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: ipamv1alpha1.SecondaryRangeParameters{SubnetworkIDRef: ref("subnet"), Name: ptr("pods"), Kind: ptr("pods"), CIDR: ptr("100.64.0.0/16")}}}
	role := &iamv1alpha1.Role{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "e2e-" + suffix}, Spec: iamv1alpha1.RoleSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: iamv1alpha1.RoleParameters{Title: ptr("E2E"), Permissions: []string{"ipam.subnetworks.get"}}}}
	group := &iamv1alpha1.Group{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "group"}, Spec: iamv1alpha1.GroupSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: iamv1alpha1.GroupParameters{Name: ptr("e2e-" + suffix), Members: []string{}}}}
	sa := &iamv1alpha1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "sa"}, Spec: iamv1alpha1.ServiceAccountSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: iamv1alpha1.ServiceAccountParameters{Name: ptr("sa-e2e-" + suffix)}}}
	tokenMR := &iamv1alpha1.ServiceAccountToken{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "token"}, Spec: iamv1alpha1.ServiceAccountTokenSpec{
		ManagedResourceSpec: xpv2.ManagedResourceSpec{ProviderConfigReference: pc, WriteConnectionSecretToReference: &xpv2.LocalSecretReference{Name: "sa-token"}},
		ForProvider:         iamv1alpha1.ServiceAccountTokenParameters{ServiceAccountIDRef: ref("sa"), Name: ptr("e2e"), ExpiresInDays: ptr[int64](1)}}}
	settings := &adminv1alpha1.Settings{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "settings"}, Spec: adminv1alpha1.SettingsSpec{ManagedResourceSpec: mrSpec(),
		ForProvider: adminv1alpha1.SettingsParameters{TrashRetentionDays: ptr[int64](7), AlertmanagerURL: ptr("https://alerts.example.com")}}}

	person := &iamv1alpha1.User{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "admin"}, Spec: iamv1alpha1.UserSpec{ // only observed
		ManagedResourceSpec: xpv2.ManagedResourceSpec{ProviderConfigReference: pc, ManagementPolicies: xpv2.ManagementPolicies{xpv2.ManagementActionObserve}},
		ForProvider:         iamv1alpha1.UserParameters{Email: ptr("admin@example.com")}}}
	group.Spec.ForProvider.MemberRefs = []xpv2.NamespacedReference{*ref("admin")}
	okta := &iamv1alpha1.IdentityProvider{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "okta-" + suffix}, Spec: iamv1alpha1.IdentityProviderSpec{
		ManagedResourceSpec: mrSpec(), ForProvider: iamv1alpha1.IdentityProviderParameters{Kind: ptr("okta"), DisplayName: ptr("Okta"),
			Issuer: ptr("https://example.okta.com"), ClientID: ptr("x"), ClientSecretEnv: ptr("IPAM_OIDC_OKTA_SECRET"), Enabled: ptr(false)}}}
	group.Spec.ForProvider.Mappings = []iamv1alpha1.GroupMapping{{ProviderRef: ref(okta.Name), ExternalGroup: "netops"}}
	viewer := &iamv1alpha1.IAMMember{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "group-views"}, Spec: iamv1alpha1.IAMMemberSpec{
		ManagedResourceSpec: mrSpec(), ForProvider: iamv1alpha1.IAMMemberParameters{StageIDRef: ref("stage"), Role: ptr("roles/ipam.viewer"), GroupIDRef: ref("group")}}}
	custom := &iamv1alpha1.IAMMember{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "sa-has-role"}, Spec: iamv1alpha1.IAMMemberSpec{
		ManagedResourceSpec: mrSpec(), ForProvider: iamv1alpha1.IAMMemberParameters{StageIDRef: ref("stage"), RoleRef: ref(role.Name), ServiceAccountIDRef: ref("sa")}}}

	hook := &adminv1alpha1.Webhook{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: "e2e-" + suffix}, Spec: adminv1alpha1.WebhookSpec{
		ManagedResourceSpec: mrSpec(), ForProvider: adminv1alpha1.WebhookParameters{Kind: ptr("json"), URLEnv: ptr("IPAM_WEBHOOK_E2E"),
			SecretEnv: ptr("IPAM_WEBHOOK_E2E_SECRET"), Events: []string{"node.deleted", "alert.firing"}}}}

	all := []client.Object{aws, stageType, org, block, stage, subnet, secondary, role, person, okta, group, sa, tokenMR, viewer, custom, settings, hook}
	for _, o := range all {
		must(o)
	}
	for _, o := range all {
		waitReady(ctx, t, kube, o)
	}

	if err := kube.Get(ctx, client.ObjectKeyFromObject(subnet), subnet); err != nil || !strings.HasSuffix(subnet.Status.AtProvider.CIDR, "/24") {
		t.Errorf("subnetwork cidr = %q, %v", subnet.Status.AtProvider.CIDR, err)
	}
	if err := kube.Get(ctx, client.ObjectKeyFromObject(org), org); err != nil || org.Spec.ForProvider.Hyperscaler == nil || *org.Spec.ForProvider.Hyperscaler != "aws" {
		t.Errorf("hyperscalerRef not resolved: %+v", org.Spec.ForProvider)
	}

	// The token in the connection Secret works.
	sec := &corev1.Secret{}
	if err := kube.Get(ctx, client.ObjectKey{Namespace: ns, Name: "sa-token"}, sec); err != nil {
		t.Fatal(err)
	}
	if string(sec.Data["url"]) != url {
		t.Errorf("url = %q", sec.Data["url"])
	}
	api, err := cloudipam.New(cloudipam.Config{URL: url, Token: string(sec.Data["token"])}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := api.Do(ctx, http.MethodGet, "/v1/auth/me", nil, 0, nil); err != nil {
		t.Errorf("the published token does not work: %v", err)
	}

	// The grant of the custom role works for the service account.
	if _, err := cloudipam.Get[cloudipam.Subnetwork](ctx, api, cloudipam.Path("/v1/subnetworks/%s", subnet.Status.AtProvider.ID)); err != nil {
		t.Errorf("the service account cannot read the subnetwork: %v", err)
	}

	// A deleted connection Secret gets a new token; the old one stops working.
	if err := kube.Delete(ctx, sec); err != nil {
		t.Fatal(err)
	}
	old := string(sec.Data["token"])
	eventually(ctx, t, "a new token in the connection Secret", func() bool {
		sec = &corev1.Secret{}
		_ = kube.Get(ctx, client.ObjectKey{Namespace: ns, Name: "sa-token"}, sec)
		return len(sec.Data["token"]) > 0 && string(sec.Data["token"]) != old
	})
	if err := api.Do(ctx, http.MethodGet, "/v1/auth/me", nil, 0, nil); err == nil {
		t.Error("the lost token still works")
	}

	// A change to the spec reaches the server.
	admin, _ := cloudipam.New(cloudipam.Config{URL: url, Token: token}, nil)
	if err := kube.Get(ctx, client.ObjectKeyFromObject(org), org); err != nil {
		t.Fatal(err)
	}
	org.Spec.ForProvider.DisplayName = ptr("Changed by e2e")
	if err := kube.Update(ctx, org); err != nil {
		t.Fatal(err)
	}
	eventually(ctx, t, "org display name updated", func() bool {
		o, err := cloudipam.Get[cloudipam.Org](ctx, admin, cloudipam.Path("/v1/orgs/%s", org.Status.AtProvider.ID))
		return err == nil && o.DisplayName == "Changed by e2e"
	})

	checkOwner(ctx, t, kube, admin, url, suffix)

	// An empty text clears a setting.
	if err := kube.Get(ctx, client.ObjectKeyFromObject(settings), settings); err != nil {
		t.Fatal(err)
	}
	settings.Spec.ForProvider.AlertmanagerURL = ptr("")
	if err := kube.Update(ctx, settings); err != nil {
		t.Fatal(err)
	}
	eventually(ctx, t, "the Alertmanager is cleared", func() bool {
		o, err := cloudipam.Get[map[string]any](ctx, admin, "/v1/settings")
		return err == nil && (*o)["alertmanager_url"] == nil
	})

	// A target becomes another kind.
	if err := kube.Get(ctx, client.ObjectKeyFromObject(hook), hook); err != nil {
		t.Fatal(err)
	}
	hook.Spec.ForProvider.Kind, hook.Spec.ForProvider.SecretEnv = ptr("slack"), ptr("")
	if err := kube.Update(ctx, hook); err != nil {
		t.Fatal(err)
	}
	hookOnServer := func() map[string]any {
		o, err := cloudipam.Get[map[string]any](ctx, admin, "/v1/settings")
		if err != nil {
			t.Fatal(err)
		}
		l, _ := (*o)["webhooks"].([]any)
		for _, h := range l {
			if h, ok := h.(map[string]any); ok && h["name"] == hook.Name {
				return h
			}
		}
		return nil
	}
	eventually(ctx, t, "the webhook is changed", func() bool {
		h := hookOnServer()
		return h["kind"] == "slack" && h["secret_env"] == nil && h["url_env"] == "IPAM_WEBHOOK_E2E"
	})

	// Everything is deleted on the server, except what was only observed.
	for i := len(all) - 1; i >= 0; i-- {
		if err := kube.Delete(ctx, all[i]); err != nil {
			t.Fatalf("delete %T: %v", all[i], err)
		}
	}
	for _, o := range all {
		eventually(ctx, t, fmt.Sprintf("%T %s gone", o, o.GetName()), func() bool {
			return apierrors.IsNotFound(kube.Get(ctx, client.ObjectKeyFromObject(o), o))
		})
	}
	if _, err := cloudipam.Get[cloudipam.Org](ctx, admin, cloudipam.Path("/v1/orgs/%s", org.Status.AtProvider.ID)); !cloudipam.IsNotFound(err) {
		t.Errorf("org still on the server: %v", err)
	}
	if h := hookOnServer(); h != nil {
		t.Errorf("webhook still on the server: %v", h)
	}
	if _, err := cloudipam.Get[cloudipam.Hyperscaler](ctx, admin, "/v1/hyperscalers/aws"); err != nil {
		t.Errorf("the observed hyperscaler was deleted: %v", err)
	}
}

type conditioned interface {
	client.Object
	GetCondition(xpv2.ConditionType) xpv2.Condition
}

func waitReady(ctx context.Context, t *testing.T, kube client.Client, o client.Object) {
	t.Helper()
	c := o.(conditioned)
	eventually(ctx, t, fmt.Sprintf("%T %s ready", o, o.GetName()), func() bool {
		if err := kube.Get(ctx, client.ObjectKeyFromObject(o), o); err != nil {
			return false
		}
		return c.GetCondition(xpv2.TypeReady).Status == corev1.ConditionTrue && c.GetCondition(xpv2.TypeSynced).Status == corev1.ConditionTrue
	}, func() string { s := c.GetCondition(xpv2.TypeSynced); return string(s.Reason) + ": " + s.Message })
}

func eventually(ctx context.Context, t *testing.T, what string, ok func() bool, detail ...func() string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		if ok() {
			return
		}
		time.Sleep(time.Second)
	}
	msg := ""
	for _, d := range detail {
		msg = d()
	}
	t.Fatalf("timed out waiting for %s %s", what, msg)
}
