package testsetup

import (
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/tlog"
	"testing"

	"github.com/stretchr/testify/require"
	"sigs.k8s.io/e2e-framework/pkg/envconf"

	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/domain"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/httpbin"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/infrastructure"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/oauth2"
	oauth2mock "github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/oauth2/mock"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/setup"
)

type Options struct {
	Prefix                   string
	NamespaceCreationOptions []infrastructure.NamespaceOption
}

func WithPrefix(prefix string) Option {
	return func(o *Options) {
		o.Prefix = prefix
	}
}

func WithSidecarInjectionEnabled() Option {
	return func(o *Options) {
		o.NamespaceCreationOptions = append(o.NamespaceCreationOptions, infrastructure.WithSidecarInjectionEnabled())
	}
}

type Option func(*Options)

func CreateNamespaceWithRandomID(t *testing.T, options ...Option) (testId string, namespaceName string, err error) {
	t.Helper()
	opts := &Options{}
	for _, opt := range options {
		opt(opts)
	}

	testId = envconf.RandomName("test-", 16)
	ns := testId
	if opts.Prefix != "" {
		ns = opts.Prefix + "-" + testId
	}
	setup.DeclareCleanup(t,
		func() {
			if err := infrastructure.DeleteNamespace(t, ns); err != nil {
				tlog.Logf(t, "Failed to delete namespace %s: %v", namespaceName, err)
			} else {
				tlog.Logf(t, "Namespace %s deleted successfully", namespaceName)
			}
		},
	)
	tlog.Logf(t, "Creating namespace %s", ns)
	return testId, ns, infrastructure.CreateNamespace(t, ns, opts.NamespaceCreationOptions...)
}

type TestBackground struct {
	TestName          string
	Namespace         string
	TargetServiceName string
	TargetServicePort int
	Provider          oauth2.Provider
}

// SetupRandomNamespaceWithOauth2MockAndHttpbin creates a namespace with a random ID,
// deploys the oauth2mock and httpbin services, and returns a TestBackground struct.
// It also sets up the namespace with sidecar injection enabled.
func SetupRandomNamespaceWithOauth2MockAndHttpbin(t *testing.T, options ...Option) (bckg TestBackground, err error) {
	t.Helper()
	options = append(options, WithSidecarInjectionEnabled())

	testId, ns, err := CreateNamespaceWithRandomID(t, options...)
	require.NoError(t, err, "Failed to create a test namespace")

	svcName, svcPort, err := httpbin.DeployHttpbin(t, ns)
	require.NoError(t, err, "Failed to deploy httpbin service")

	// On Gardener, kyma-gateway serves a shoot-specific wildcard
	// (*.<shoot-domain>) that Route 53 publishes; on k3d it serves
	// *.local.kyma.dev aliased to 127.0.0.1. Passing that domain into
	// DeployMock makes the OAuth2 mock advertise a TokenURL that clients
	// outside the cluster can actually resolve. Falling back to the
	// oauth2mock package default (local.kyma.dev) when kyma-gateway is
	// absent or empty keeps k3d behaviour unchanged.
	mockOpts := []oauth2mock.Option{}
	if d, derr := domain.GetFromGateway(t, "kyma-gateway", "kyma-system"); derr == nil && d != "" {
		mockOpts = append(mockOpts, oauth2mock.WithDomain(d))
	}

	mock, err := oauth2mock.DeployMock(t, ns, mockOpts...)
	require.NoError(t, err, "Failed to deploy oauth2mock")

	return TestBackground{
		TestName:          testId,
		Namespace:         ns,
		TargetServiceName: svcName,
		TargetServicePort: svcPort,
		Provider:          mock,
	}, nil
}

func SetupRandomNamespaceWithHttpbin(t *testing.T, options ...Option) (bckg TestBackground, err error) {
	t.Helper()
	options = append(options, WithSidecarInjectionEnabled())

	testId, ns, err := CreateNamespaceWithRandomID(t, options...)
	require.NoError(t, err, "Failed to create a test namespace")

	svcName, svcPort, err := httpbin.DeployHttpbin(t, ns)
	require.NoError(t, err, "Failed to deploy httpbin service")

	return TestBackground{
		TestName:          testId,
		Namespace:         ns,
		TargetServiceName: svcName,
		TargetServicePort: svcPort,
		Provider:          nil,
	}, nil
}
