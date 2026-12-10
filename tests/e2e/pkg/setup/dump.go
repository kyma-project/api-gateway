package setup

import (
	"bytes"
	"context"
	"fmt"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/tlog"
	"log"
	"os"
	"path"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"sigs.k8s.io/yaml"

	"github.com/kyma-project/api-gateway/tests/e2e/pkg/artifacts"
	"github.com/kyma-project/api-gateway/tests/e2e/pkg/helpers/client"
)

const (
	podLogsDir     = "pod-logs"
	podLogFileName = "%s-%s@%s.log"
)

// knownDeprecatedResources lists resources that are deprecated at the Kubernetes
// level and have no non-deprecated alternative. Skipping them keeps DumpClusterResources
// from triggering the deprecated-API detector, while still keeping the detector strict
// for resources we actually control.
// Key format: "<group>/<resource>"; core-group resources use "core/<resource>".
// NOTE: keep this list in sync with the CI compatibility-check allowlist in
// .github/actions/k8s-compatibility-test-*/action.yaml.
var knownDeprecatedResources = map[string]string{
	// Deprecated since k8s v1.19, no replacement.
	"core/componentstatuses": "deprecated since k8s v1.19, no replacement",
	// Deprecated since k8s v1.33; used internally by k3d/Gardener, not our code.
	"core/endpoints": "deprecated since k8s v1.33, used internally by k3d/Gardener (https://github.com/gardener/gardener/issues/12154)",
}

func isKnownDeprecated(groupVersion, resource string) (bool, string) {
	gv, err := schema.ParseGroupVersion(groupVersion)
	if err != nil {
		return false, ""
	}
	group := gv.Group
	if group == "" {
		group = "core"
	}
	reason, deprecated := knownDeprecatedResources[group+"/"+resource]
	return deprecated, reason
}

func DumpClusterResources(t *testing.T) {
	t.Helper()
	basePath := artifacts.Root()
	dumpPath := path.Join(basePath, artifacts.TestRunTimestamp(), artifacts.SanitizePathComponent(t.Name()), "resources")
	_, err := os.Stat(dumpPath)
	if !os.IsNotExist(err) {
		return
	}

	dir := os.MkdirAll(dumpPath, 0o755)
	storeLogsFromAllPods(t, basePath)

	r, err := client.ResourcesClient(t)
	if err != nil {
		tlog.Logf(t, "Could not create resources client: err=%s", err)
		return
	}
	discoClient, err := discovery.NewDiscoveryClientForConfig(r.GetConfig())
	if err != nil {
		log.Fatalf("Error creating discovery client: %v", err)
	}
	serverPreferredResources, err := discovery.ServerPreferredResources(discoClient)
	if err != nil {
		tlog.Logf(t, "Could not get server preferred resources: err=%s", err)
		return
	}

	tlog.Logf(t, "Found %d server preferred resources", len(serverPreferredResources))
	tlog.Logf(t, "Dumping all cluster resources to %s", dumpPath)
	for _, serverPreferredResource := range serverPreferredResources {
		for _, apiResource := range serverPreferredResource.APIResources {
			resourceName := apiResource.Name
			if deprecated, reason := isKnownDeprecated(serverPreferredResource.GroupVersion, resourceName); deprecated {
				tlog.Logf(t, "Skipping deprecated resource %s/%s: %s", serverPreferredResource.GroupVersion, resourceName, reason)
				continue
			}
			var unstructuredList = &unstructured.UnstructuredList{}
			groupVersion, err := schema.ParseGroupVersion(serverPreferredResource.GroupVersion)
			if err != nil {
				tlog.Logf(t, "Could not parse group version: err=%s", err)
				continue
			}
			unstructuredList.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   groupVersion.Group,
				Version: groupVersion.Version,
				Kind:    apiResource.Kind,
			})
			err = r.List(context.Background(), unstructuredList)
			if err != nil {
				tlog.Logf(t, "Could not list resources for CRD %s: err=%s", resourceName, err)
				continue
			}
			fileName := path.Join(dumpPath, resourceName)
			if dir != nil {
				tlog.Logf(t, "Could not create log directory: err=%s", dir)
				continue
			}
			fileHandle, err := os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				tlog.Logf(t, "Could not open log file: err=%s", err)
				continue
			}
			resourceYaml, err := yaml.Marshal(unstructuredList)
			if err != nil {
				tlog.Logf(t, "Could not marshal resource to JSON: err=%s", err)
				continue
			}
			_, err = fileHandle.WriteString(string(resourceYaml))
			if err != nil {
				tlog.Logf(t, "Could not write to log file: err=%s", err)
				continue
			}

			err = fileHandle.Close()
			if err != nil {
				tlog.Logf(t, "Could not close log file: err=%s", err)
			}
		}
	}
}

func storeLogsFromAllPods(t *testing.T, basePath string) {
	t.Helper()
	if _, err := os.Stat(path.Join(basePath, artifacts.TestRunTimestamp(), artifacts.SanitizePathComponent(t.Name()), podLogsDir)); !os.IsNotExist(err) {
		return
	}
	r, err := client.ResourcesClient(t)
	if err != nil {
		tlog.Logf(t, "Could not create resources client: err=%s", err)
		return
	}
	podList := &corev1.PodList{}
	err = r.List(context.Background(), podList)
	if err != nil {
		tlog.Logf(t, "Could not list pods: err=%s", err)
		return
	}
	p := path.Join(basePath, artifacts.TestRunTimestamp(), artifacts.SanitizePathComponent(t.Name()), podLogsDir)
	err = os.MkdirAll(p, 0o755)
	if err != nil {
		tlog.Logf(t, "Could not create log directory: err=%s", err)
		return
	}
	for _, pod := range podList.Items {
		err := storeLogsFromPodToFile(t, basePath, pod.Namespace, pod.Name)
		if err != nil {
			tlog.Logf(t, "Could not get logs from pod %s in namespace %s: err=%s", pod.Name, pod.Namespace, err)
		}
	}
}

func storeLogsFromPodToFile(t *testing.T, basePath, namespace, podName string) error {
	t.Helper()

	clientSet, err := client.GetClientSet(t)
	if err != nil {
		tlog.Logf(t, "Could not get client set: err=%s", err)
		return err
	}
	pod, err := clientSet.CoreV1().Pods(namespace).Get(context.Background(), podName, metav1.GetOptions{})
	if err != nil {
		tlog.Logf(t, "Could not get pod: err=%s", err)
		return err
	}
	for _, container := range pod.Spec.Containers {
		logsStream, err := clientSet.CoreV1().Pods(namespace).GetLogs(podName, &corev1.PodLogOptions{
			Timestamps: true,
			Container:  container.Name,
		}).Stream(context.Background())
		if err != nil {
			tlog.Logf(t, "Could not get logs stream: err=%s", err)
			return err
		}
		buf := new(bytes.Buffer)
		_, err = buf.ReadFrom(logsStream)
		if err != nil {
			tlog.Logf(t, "Could not read logs stream: err=%s", err)
			return err
		}

		fileName := path.Join(basePath, artifacts.TestRunTimestamp(), artifacts.SanitizePathComponent(t.Name()), podLogsDir, fmt.Sprintf(podLogFileName, podName, container.Name, namespace))
		fileHandle, err := os.OpenFile(fileName, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			tlog.Logf(t, "Could not open log file: err=%s", err)
			return err
		}
		_, err = fileHandle.WriteString(buf.String())
		if err != nil {
			tlog.Logf(t, "Could not write to log file: err=%s", err)
			return err
		}
		err = fileHandle.Close()
		if err != nil {
			tlog.Logf(t, "Could not close log file: err=%s", err)
		}
		err = logsStream.Close()
		if err != nil {
			tlog.Logf(t, "Could not close logs stream: err=%s", err)
		}
	}
	return nil
}
