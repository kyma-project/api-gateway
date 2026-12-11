# Security Considerations

The API Gateway module supports several cross-namespace and certificate-handling features. When misconfigured, these features can allow unintended access to your resources. This document explains the risks and provides guidance on how to use these capabilities safely.

## Cross-Namespace Service Exposure

An APIRule can expose a Service that lives in a namespace different from the APIRule itself. To do so, you set the namespace in the **service.namespace** field. For more information, see [Expose Multiple Workloads](../expose-workloads/expose-multiple-workloads.md).

### Risk

Anyone with permission to create or edit APIRules in one namespace can expose a Service in another namespace, as long as the target Service exists. This means that granting APIRule write access in one namespace effectively grants permission to expose Services across namespace boundaries. If such a namespace is compromised or APIRule write access within it is granted too broadly, APIRules in that namespace can be used to expose internal workloads that weren't intended to be externally accessible.

### How to Avoid Misuse

- Scope APIRule RBAC narrowly. Grant permission to create or modify APIRules (`create`, `update`, and `patch`) only in namespaces where exposure is expected and only to trusted principals.
- Treat APIRule write access as equivalent to Service-exposure authority for the whole cluster, not just the local namespace.
- Audit APIRules for `service.namespace` values that point outside the APIRule's own namespace, and confirm each is intentional.
- Do not place APIRule-writing workloads and sensitive internal Services under the same lax RBAC policy.

## Cross-Namespace Gateway Reference

An APIRule references a Gateway using the `namespace/gateway` format in the **spec.gateway** field. This reference can point to a Gateway in the same namespace as the APIRule or in another namespace. For more information, see [APIRule Custom Resource](../custom-resources/apirule/04-10-apirule-custom-resource.md).

### Risk

Anyone with permission to create or edit APIRules can attach routes to any Gateway they can name, including shared or privileged Gateways (for example, a central ingress Gateway). This allows workloads to be exposed using a hostname or TLS configuration owned by another team, potentially leading to host or route collisions on a shared Gateway.

### How to Avoid Misuse

- Restrict who can create APIRules that target shared or central Gateways. Use separate namespaces and RBAC for teams that must not share a Gateway.
- Review the set of APIRules bound to each shared Gateway periodically; a Gateway is only as trustworthy as every APIRule allowed to reference it.
- Use distinct Gateways per trust boundary rather than one Gateway referenced across many namespaces.

## Cross-Namespace CA Secret Reference (ExternalGateway)

The ExternalGateway **caSecretRef** references the Secret holding the CA certificate used to validate client certificates during the mTLS handshake. If the namespace is not specified, it defaults to the ExternalGateway's own namespace. Specifying a namespace allows the reference to point to a Secret in any namespace. For more information, see [ExternalGateway Custom Resource](../custom-resources/externalgateway/externalgateway-custom-resource.md).

### Risk

The API Gateway controller resolves **caSecretRef** with its own cluster-wide permissions, not with the permissions of the ExternalGateway author. It does not check that the referenced namespace matches the ExternalGateway's namespace. As a result, anyone who can create or update an ExternalGateway in any namespace can make the controller:

- Read a Secret from any namespace, including other tenants' namespaces, `istio-system`, or `kube-system`.
- Copy that Secret's value into `istio-system` and use it as the mTLS trust anchor for client certificates. If the Secret has exactly one key, the controller uses it whether or not it holds a CA certificate.
- Report the Secret's key names in the ExternalGateway status when the Secret has several keys and none is `ca.crt`. The ExternalGateway author can read that status, so they learn whether a Secret exists in another namespace and what keys it holds.

In effect, ExternalGateway write access grants indirect read access to Secrets across the cluster and lets the author pick the trust root that the shared gateway accepts.

### How to Avoid Misuse

- Treat permission to perform `create`, `update`, or `patch` operations on ExternalGateways as a cluster-level privilege. Grant it only to trusted cluster operators, never to namespace-scoped tenants.
- Enforce same-namespace references with an admission policy, for example a ValidatingAdmissionPolicy that rejects an ExternalGateway whose `spec.caSecretRef.namespace` is set and differs from `metadata.namespace`.
- Omit `caSecretRef.namespace` so the Secret resolves to the ExternalGateway's own namespace, and keep the ExternalGateway and its CA Secret under the same ownership.
- Keep only the CA certificate in the referenced Secret, under the `ca.crt` key, and restrict write access to that Secret to trusted operators.
- Audit existing ExternalGateways for cross-namespace `caSecretRef` values and for status messages that list Secret keys.
