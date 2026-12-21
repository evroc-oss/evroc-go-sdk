# Changelog

All notable changes to the evroc Go SDK will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.15.1] - 2026-12-21

### Added
- `evroc.WithUserAgent` option to set a custom User-Agent on API requests.

## [0.15.0] - 2026-12-15

### Breaking Changes
- **LoadBalancer types**: the zone fields are now plain `string`s, like the zones in the other APIs. The `LoadbalancerSpecBackendNetworkSubnetsZone` type and its constants `A`, `B` and `C` are removed
- **LoadBalancer types**: `LoadbalancerSpec.PublicIPRef` is now a `*string`, since internal load balancers have no public IP. `LoadBalancerBuilder.WithPublicIPRef` is unchanged and leaves the field unset when no reference is given

### Added
- **LoadBalancer internal load balancers**: `LoadbalancerSpec.Scheme` (`External` or `Internal`) and `FrontendNetwork`, and the per-zone private addresses in the `LoadbalancerStatus` networking `ZonalAddresses`
- **LoadBalancer builder**: `WithScheme`, `WithFrontendNetwork` and `WithBackendNetwork` on `LoadBalancerBuilder`, to create internal load balancers. The networks take a VPC reference and the subnet references keyed by zone

### Changed
- Update dependencies: `go-jose` v4.1.9, `prometheus/client_golang` v1.25.0, `golang.org/x/oauth2` v0.38.0 and `oapi-codegen/runtime` v1.10.0. The example modules also move to newer `golang.org/x/crypto`, `golang.org/x/net` and `klauspost/compress` releases that fix security advisories

## [0.14.1] - 2026-12-15

### Fixed
- Revert the change to only match a 404 whose reason is `NotFound` in `errors.Is(err, ErrNotFound)`. Resource APIs may return other valid strings for a missing resource, e.g. `NOT_FOUND`, and these need to match on `errors.Is(err, ErrNotFound)`.

## [0.14.0] - 2026-12-10

### Breaking Changes
- **Compute CustomDiskImages**: bucket service accounts are optional and deprecated, following the API. `NewCustomDiskImageBuilder(name, bucketRef, objectPath)` no longer takes one, so the evroc-managed service account reads the bucket (the API rejected the empty reference the builder used to send); add the deprecated `WithBucketServiceAccount(ref)` to keep using one. `CustomDiskImageSpecSource.ServiceAccountRef` is now a `*string`

## [0.13.0] - 2026-12-09

### Breaking Changes
- **LoadBalancer types**: regenerating `types/loadbalancer` with `oapi-codegen` v2.9.0 renames the certificate condition status constants `False`, `True` and `Unknown` to `LoadbalancercertificateStatusConditionsItemStatusFalse`, `...True` and `...Unknown`, and no longer emits `BearerAuthScopes` in that package

### Added
- **LoadBalancer TLSRoutes**: `client.LoadBalancer().TLSRoutes()` with CRUD, `NewTLSRouteBuilder`, waiters, `IsTLSRouteReady` and `TLSRouteRef`. A TLSRoute matches the TLS server name (SNI) sent by the client and passes the connection through to a backend service without terminating TLS
- **LoadBalancer listeners**: the `TLS` protocol, for TLS passthrough listeners that reference TLSRoutes
- `examples/tls-passthrough`: two backends that terminate TLS behind one address, routed by server name

## [0.12.0] - 2026-12-01

### Breaking Changes
- The SDK now requires Go 1.26 or later.

### Security
- Bump the code generator dependencies (`oapi-codegen` v2.9.0, `kin-openapi` v0.153.0) to clear the kin-openapi advisories flagged by dependency scanning. They are only used to generate code from the OpenAPI specs; none of the affected code is part of the SDK. The generated code is unchanged.

### Fixed
- `errors.Is(err, ErrNotFound)` now matches only a 404 whose reason is `NotFound`, which is what the resource APIs return for a missing resource. The API gateway also answers 404 (reason `Not Found`) for paths it cannot route, for example while a backend is unavailable; that was reported as "resource not found", so callers treating `ErrNotFound` as "deleted" could act on resources that still existed. Such responses are still returned as an `*APIError` with status 404. Test servers that fake a missing resource must now send `{"reason":"NotFound"}`.

### Added
- `ReasonNotFound`, the API reason code for a missing resource.

## [0.11.0] - 2026-11-11

### Breaking Changes
- **LoadBalancer**: the SDK now targets LoadBalancer `v1alpha2`; existing resources are served unchanged by the new version
- **LoadBalancer L4Routes**: `Spec.DefaultBackendServiceRef` is now `Spec.BackendServiceRef`, following the API
- **LoadBalancer BackendServices**: `Spec.IpProtocolSelection` is now required and no longer a pointer; set it with `BackendServiceBuilder.WithIPProtocol`

### Added
- **LoadBalancer HTTPRoutes**: `client.LoadBalancer().HTTPRoutes()` with CRUD, `NewHTTPRouteBuilder`, waiters, `IsHTTPRouteReady` and `HTTPRouteRef`
- **LoadBalancer Certificates**: `client.LoadBalancer().LoadBalancerCertificates()` with create/get/list/delete, `UploadContent` (certificate and private key) and `RenewCertificate` (certificate only, keeping the stored key), `NewLoadBalancerCertificateBuilder`, waiters, `IsCertificateReady` and `LoadBalancerCertificateRef`
- **LoadBalancer listeners**: HTTP and HTTPS protocols, with `tls.certificateRef` for HTTPS termination

## [0.10.4] - 2026-11-10

### Fixed
- The SDK's HTTP client now honors the `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` environment variables for both token and API requests. Clients created with `WithHTTPClient` are unaffected.

## [0.10.3] - 2026-11-10

### Added
- `Client.Close()` releases the client's idle HTTP connections, which otherwise stay open for 90 seconds. Call it when discarding short-lived clients.

## [0.10.2] - 2026-11-02

### Fixed
- Add API-backed `ComputeProfiles().Validate` and `DiskImages().Validate` methods using the current list endpoints. API errors are propagated without falling back to static catalogs.
- Cache each catalog on first successful validation, without expiry or automatic refresh; allow sharing snapshots across clients with the same endpoint and credentials.
- Deprecate static catalog validation helpers while preserving their existing behavior.

## [0.10.1] - 2026-10-26

### Added
- **Load Balancer BackendServices**: `BackendServiceBuilder.WithHealthCheckDisableProxyProtocol` omits PROXY headers from health checks while preserving the backend traffic setting.

## [0.10.0] - 2026-10-21

### Breaking Changes
- **IAM**: the SDK now targets IAM `v1beta2` (v1beta1 is deprecated upstream), which rejects RoleBinding names not derived from the principal; RoleBinding metadata fields now use `ProjectMetadataRequest`/`OrgMetadataRequest` (and their `Patch`/`Response` variants), and `GlobalOrgMetadataRequest`/`RequestPatch`/`Response` are removed
- **Compute DiskImages**: `Spec.OsArch` is now `Spec.Architecture` and `Spec.DefaultSize` is now `Spec.DefaultDiskSize`, following the API
- **Types**: generated `*Params` and `*JSONRequestBody` types are renamed after the API's operation IDs (e.g. `ListDisksParams`), and IAM ones from `…IamV1beta1…` to `…IamV1beta2…`; `Error.Debug` is now a `string`
- **IAM RoleBindings**: `ListMyRoleBindings` returns `AnyScopeListResponse`, so org-scoped bindings carry `metadata.organization`
- **Compute ComputeProfiles**: `ComputeprofileSpecGpus.LocalDisk` is now `*int32` (nil or 0 means no local disk)

### Added
- **IAM ServiceAccountCredentials**: `Revoke(ctx, name, reason)`; HMAC-SigV4 credentials via `ServiceAccountCredentialBuilder.WithHMACSigV4()`
- **KMS** (v1): `client.KMS().Keys()` with CRUD and `Activate`, `Suspend`, `Rotate`, `Trim`, `Import`, `RotateImported`, `AbortDeletion`, `AbortTrimming`
- **Compute VirtualMachines**: `ConsoleLogs` for the last 1,000 console log lines
- **Quotas**: `HotswapDiskAttachments` quota
- **Think**: `Sunset` date on shared models

## [0.9.3] - 2026-10-16

### Added
- **Error handling**: exported `APIError` type alias and `IsQuotaError(err)` helper for detecting quota-exceeded errors (HTTP 403, reason `InsufficientQuota`); `evroc.ReasonInsufficientQuota` constant for the API's stable reason code

## [0.9.2] - 2026-10-05

### Added
- Add typed `WithDiskImage`, `WithComputeProfile`, and `SetComputeProfile` methods; existing string APIs remain supported.
- Add custom disk image registration, references, waiters, and `DiskBuilder.WithCustomImage`.
- **Load Balancer BackendServices**: `BackendServiceBuilder.WithHealthCheckPort` to health check a port other than the backend service port

## [0.9.1] - 2026-09-08

### Added
- **Compute VirtualMachines**: `VirtualMachineUpdateBuilder.SetStackType` to change a VM's network stack type

## [0.9.0] - 2026-09-03

### Breaking Changes
- **IAM RoleBindings**: `CreateProjectRoleBinding` and `CreateOrgRoleBinding` no longer accept a caller-supplied `Metadata.Id`; the name is always derived from `Spec.Principal` (`u-{user uuid}` for users, `sa-{project}.{service account name}` for service accounts) and any value the caller sets is overwritten, matching the naming convention IAM now enforces server-side

### Added
- **IAM RoleBindings**: exported `iam.DeriveRoleBindingName(principal string) (string, error)` so callers can compute a binding's expected name from its principal without a round trip

## [0.8.0] - 2026-08-18

### Added
- **Storage Buckets**: lifecycle policy support (`Spec.LifecyclePolicy`) — rules for object expiration, non-current version cleanup, multipart upload aborts, and filters
- **Compute ComputeProfiles**: Get/List for compute profiles (CPU and GPU)
- **Compute DiskImages**: Get/List for evroc-provided disk images

### Breaking Changes
- **IAM PermissionSets**: removed — the API was deleted upstream in favor of FGA-backed RoleBindings; use `RoleBindings()` (project/org bindings, assign/revoke). `PermissionSets()`, `NewPermissionSetBuilder`, and all `PermissionSet*` types are gone
- **Storage/Quotas Types**: regenerated — `BucketPatchRequest`, `BucketServiceAccountPatchRequest`, `FilestorePatchRequest`, and `*MetadataRequestPatch` types removed; patch bodies now reuse the full request types

## [0.7.3] - 2026-07-17

### Fixed
- **Release workflow**: examples are now built with Go 1.25, matching CI — the v0.7.2 release failed to publish because two examples require Go 1.25 (no SDK code changes)

## [0.7.2] - 2026-07-16

### Added
- **IAM RoleBindings**: full CRUD for project-scoped role bindings (Create, Get, List, Delete, Patch)
- **IAM RoleBindings**: full CRUD for organization-scoped role bindings
- **IAM RoleBindings**: organization-scoped assign/revoke (`AssignOrgRole`, `RevokeOrgRole`)
- **IAM Access Evaluation**: `TestPermissions` (check caller's own permissions) and `CheckAccess` (check another principal's permissions)
- **IAM Caller Bindings**: `ListMyRoleBindings` returns all role bindings for the authenticated caller
- **IAM Roles**: `RoleKubernetesCSIAgent` and `RoleKubernetesCCMAgent` role constants
- **IAM ServiceAccountCredentials**: `HmacSigv4` credential type for S3 SigV4 authentication
- **REST Client**: `OrgScopedCollectionPath` and `OrgScopedResourcePath` path builders

### Breaking Changes
- **IAM Types**: regenerated from OpenAPI spec — `RoleInfo.ID` is now `RoleInfo.Id`, `RoleInfo.Description` is now `*string`, `RoleInfo.Scope` is now `RoleInfoScope` (typed string)
- **IAM Types**: `RoleList` is now an alias for `RoleListResponse` with `Items *[]RoleInfo` (pointer to slice)
- **IAM Types**: `AssignRoleRequest.Resources` is now `*[]string` (pointer to slice)
- **IAM Types**: `AssignProjectRole` and `RevokeProjectRole` now return `*Rolebinding` instead of `*RoleBindingResponse`
- **IAM Types**: `RoleBindingResponse` and `RoleBindingEntry` removed — replaced by generated `Rolebinding`, `RolebindingSpec`, `RoleEntry`

## [0.7.1] - 2026-07-10

### Fixed
- **LoadBalancer BackendService**: `status.backends` is now correctly typed as `[]BackendserviceStatusBackendsItem` (was `int`)

## [0.7.0] - 2026-07-08

### Added
- **IAM ServiceAccounts**: create, get, list, patch, delete service accounts
- **IAM ServiceAccountCredentials**: create, get, list, delete credentials (private key returned only at creation)
- **LoadBalancer BackendService**: `ipProtocolSelection` field (IPv4/IPv6)
- **Compute Snapshots**: Patch operation
- **Storage BucketServiceAccountSecrets**: migrated from handwritten to codegen
- New example: `service-account-lifecycle` — full SA + credential creation flow
- E2E test for IAM ServiceAccount/Credential lifecycle

### Breaking Changes
- `ServiceAccountCredentials()` now requires a `serviceAccountID` parameter
- Removed `BackendserviceSpecHealthCheck.Https` and related types
- Removed `VirtualMachineSpec.LoadBalancerMemberships`

## [0.6.0] - 2026-06-18

### Added
- **LoadBalancer API** (v1alpha1): L4 load balancers, backend pools/services, L4 routes — builders, waiters, helpers
- **Snapshots**: create disks from snapshots, full CRUD, waiters
- **VPC and Subnet CRUD**: create, delete, patch — previously read-only
- VM dual-stack networking: `WithDualStack()`, `WithSubnet()`
- Auto-default `vpcRef` on SecurityGroup and `subnetRef` on VM create
- Label filtering helpers (`filter` package)
- Update builders for IAM, Think, HotswapDiskAttachment

### Changed
- Compute and Networking APIs upgraded from v1beta1 to v1beta2

### Fixed
- `RemovePublicIP()` now correctly clears the public IP reference from a VM

## [0.5.0] - 2026-05-28

### Added
- FileStore (NFS) support in the storage API — CRUD, builder, waiters, and example
- Service account JWT bearer authentication (`EVROC_SERVICE_ACCOUNT_ID` + `EVROC_SERVICE_ACCOUNT_SECRET`)

## [0.4.1] - 2026-05-05

### Fixed
- Fix LICENSE file typo preventing pkg.go.dev documentation display

## [0.4.0] - 2026-05-01
Public release

### Added

#### Core Features
- OAuth2/OIDC authentication with automatic token refresh
- Configuration via environment variables, YAML file, or evroc CLI config
- Context support for cancellation and timeouts
- Automatic retry logic with exponential backoff
- Prometheus metrics integration
- Type-safe API clients generated from OpenAPI specifications
- Go module integrity verification via checksum database
- Automated pkg.go.dev indexing

#### Compute API
- VirtualMachines - Create, read, update, delete VMs
- Disks - Manage persistent storage volumes
- PlacementGroups - Control VM placement for high availability
- HotswapDiskAttachments - Attach/detach disks without VM restart

#### Networking API
- VirtualPrivateClouds - Read VPC configurations
- Subnets - Read subnet configurations
- SecurityGroups - Manage firewall rules with builder pattern
- PublicIPs - Allocate and manage public IP addresses

#### IAM API
- PermissionSets - Manage access control policies
- Projects - Manage project resources

#### Storage API
- Buckets - S3-compatible object storage with versioning and locking
- BucketServiceAccounts - Service account credentials for S3 access
- Presigned URL support for browser uploads/downloads
- Waiter utilities for credential availability

#### Developer Experience
- Builder pattern for resource creation with fluent APIs
- Waiter utilities for async operations (WaitForReady, WaitForDeleted)
- Comprehensive examples with inline documentation
- End-to-end test suite for all major resources
- Supply chain security documentation

[Unreleased]: https://github.com/evroc-oss/evroc-go-sdk/compare/v0.15.1...HEAD
[0.4.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.4.0
[0.4.1]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.4.1
[0.5.1]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.5.1
[0.7.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.7.0
[0.7.2]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.7.2
[0.7.3]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.7.3
[0.8.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.8.0
[0.9.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.9.0
[0.9.1]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.9.1
[0.9.2]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.9.2
[0.9.3]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.9.3
[0.10.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.10.0

[0.10.1]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.10.1

[0.10.2]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.10.2
[0.10.3]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.10.3
[0.10.4]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.10.4
[0.11.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.11.0
[0.12.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.12.0
[0.13.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.13.0
[0.14.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.14.0
[0.14.1]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.14.1
[0.15.0]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.15.0
[0.15.1]: https://github.com/evroc-oss/evroc-go-sdk/releases/tag/v0.15.1
