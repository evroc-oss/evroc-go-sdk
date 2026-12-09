// Copyright 2026 evroc
// SPDX-License-Identifier: Apache-2.0

//go:build e2e

package loadbalancer_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/evroc-oss/evroc-go-sdk/compute"
	"github.com/evroc-oss/evroc-go-sdk/internal/e2etest"
	"github.com/evroc-oss/evroc-go-sdk/loadbalancer"
	"github.com/evroc-oss/evroc-go-sdk/networking"
	lbtypes "github.com/evroc-oss/evroc-go-sdk/types/loadbalancer"
)

const (
	tlsBackendPort     = 8443
	tlsRouteTimeout    = 3 * time.Minute
	tlsPassthroughWait = 5 * time.Minute
)

// TestE2E_LoadBalancer_TLSPassthrough creates a VM that serves TLS with its own
// self-signed certificate, exposes it through a TLS listener and a TLSRoute,
// and checks that a connection with the route's server name reaches the VM
// with the VM's certificate (the load balancer does not terminate TLS), while
// a connection with another server name cannot complete the handshake.
func TestE2E_LoadBalancer_TLSPassthrough(t *testing.T) {
	e2etest.PreCheck(t)

	ctx := context.Background()
	client, lb := newTestClient(t)

	suffix := e2etest.RandomName("tls")
	sgName := "sg-" + suffix
	diskName := "disk-" + suffix
	vmName := "vm-" + suffix
	ipName := "ip-" + suffix
	poolName := "pool-" + suffix
	svcName := "svc-" + suffix
	routeName := "tlsroute-" + suffix
	lbName := "lb-" + suffix
	hostname := suffix + ".example.test"

	var routeDeleted, lbDeleted bool

	// --- Security group (allow the TLS backend port) ---
	t.Logf("Creating security group: %s", sgName)
	sg, err := client.Networking().SecurityGroups().Create(ctx,
		networking.NewSecurityGroupBuilder(sgName).
			AllowIngressRule("allow-tls-backend", "TCP", int32(tlsBackendPort), 0, "0.0.0.0/0").
			AllowAllEgress().
			Build(),
	)
	if err != nil {
		t.Fatalf("failed to create security group: %v", err)
	}
	t.Cleanup(func() {
		client.Networking().SecurityGroups().Delete(ctx, sgName)
		client.Networking().SecurityGroups().WaitForDeleted(ctx, sgName, deleteTimeout)
	})

	// --- Disk ---
	t.Logf("Creating disk: %s", diskName)
	disk, err := compute.NewDiskBuilder(diskName).
		WithSizeGB(e2etest.TestDiskSizeGB).
		WithImage(string(e2etest.TestDiskImage)).
		WithZone(e2etest.TestDiskZone).
		Create(ctx, client.Compute().Disks())
	if err != nil {
		t.Fatalf("failed to create disk: %v", err)
	}
	t.Cleanup(func() { client.Compute().Disks().Delete(ctx, diskName) })
	if _, err := client.Compute().Disks().WaitForReady(ctx, diskName, e2etest.DiskReadyTimeout); err != nil {
		t.Fatalf("disk never became ready: %v", err)
	}

	// --- VM ---
	// cloud-init: serve TLS on the backend port with a self-signed certificate
	// whose common name is the VM name, so the test can tell who answered.
	cloudInit := fmt.Sprintf(`#cloud-config
runcmd:
  - openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=%s -keyout /tmp/backend.key -out /tmp/backend.crt
  - nohup openssl s_server -accept %d -cert /tmp/backend.crt -key /tmp/backend.key -www &
`, vmName, tlsBackendPort)

	t.Logf("Creating VM: %s", vmName)
	vm, err := compute.NewVirtualMachineBuilder(vmName).
		WithVMInstanceType(string(e2etest.TestVMSize)).
		WithBootDisk(disk.Ref()).
		WithSecurityGroup(sg.Ref()).
		WithCloudInit(cloudInit).
		WithZone(e2etest.TestVMZone).
		Create(ctx, client.Compute().VirtualMachines())
	if err != nil {
		t.Fatalf("failed to create VM: %v", err)
	}
	t.Cleanup(func() {
		client.Compute().VirtualMachines().Delete(ctx, vmName)
		client.Compute().VirtualMachines().WaitForDeleted(ctx, vmName, e2etest.VMDeletionTimeout)
	})
	if _, err := client.Compute().VirtualMachines().WaitForReady(ctx, vmName, e2etest.VMReadyTimeout); err != nil {
		t.Fatalf("VM never became ready: %v", err)
	}

	// --- Public IP ---
	t.Logf("Creating public IP: %s", ipName)
	if _, err := client.Networking().PublicIPs().Create(ctx, networking.NewPublicIPBuilder(ipName).Build()); err != nil {
		t.Fatalf("failed to create public IP: %v", err)
	}
	t.Cleanup(func() {
		client.Networking().PublicIPs().Delete(ctx, ipName)
		client.Networking().PublicIPs().WaitForDeleted(ctx, ipName, deleteTimeout)
	})
	readyIP, err := client.Networking().PublicIPs().WaitForReady(ctx, ipName, ipReadyTimeout)
	if err != nil {
		t.Fatalf("public IP never became ready: %v", err)
	}
	ipAddr := networking.GetPublicIPAddress(readyIP)
	t.Logf("Public IP allocated: %s", ipAddr)

	// --- LB cleanup registrations (LIFO: first registered = last to run) ---
	t.Cleanup(func() {
		lb.BackendPools().Delete(ctx, poolName)
		lb.BackendPools().WaitForDeleted(ctx, poolName, deleteTimeout)
	})
	t.Cleanup(func() {
		lb.BackendServices().Delete(ctx, svcName)
		lb.BackendServices().WaitForDeleted(ctx, svcName, deleteTimeout)
	})
	t.Cleanup(func() {
		if !routeDeleted {
			t.Logf("Cleaning up TLS route: %s", routeName)
			lb.TLSRoutes().Delete(ctx, routeName)
			lb.TLSRoutes().WaitForDeleted(ctx, routeName, deleteTimeout)
		}
	})
	t.Cleanup(func() {
		if !lbDeleted {
			t.Logf("Cleaning up load balancer: %s", lbName)
			lb.LoadBalancers().Delete(ctx, lbName)
			lb.LoadBalancers().WaitForDeleted(ctx, lbName, deleteTimeout)
		}
	})

	// --- BackendPool and BackendService ---
	t.Logf("Creating backend pool: %s", poolName)
	if _, err := loadbalancer.NewBackendPoolBuilder(poolName).
		WithBackendRefs([]string{string(vm.Ref())}).
		Create(ctx, lb.BackendPools()); err != nil {
		t.Fatalf("failed to create backend pool: %v", err)
	}

	t.Logf("Creating backend service: %s", svcName)
	if _, err := loadbalancer.NewBackendServiceBuilder(svcName).
		WithPort(tlsBackendPort).
		WithIPProtocol(lbtypes.IPv4).
		WithBackendPoolRef(lb.BackendPoolRef(poolName)).
		WithTCPHealthCheck().
		Create(ctx, lb.BackendServices()); err != nil {
		t.Fatalf("failed to create backend service: %v", err)
	}

	// --- TLSRoute ---
	t.Logf("Creating TLS route: %s (hostname %s)", routeName, hostname)
	route, err := loadbalancer.NewTLSRouteBuilder(routeName).
		WithHostnames(hostname).
		WithBackendServiceRef(lb.BackendServiceRef(svcName)).
		Create(ctx, lb.TLSRoutes())
	if err != nil {
		t.Fatalf("failed to create TLS route: %v", err)
	}
	e2etest.MustGetID(t, route.Metadata.Id, "TLS route")

	t.Logf("Getting TLS route: %s", routeName)
	route, err = lb.TLSRoutes().Get(ctx, routeName)
	if err != nil {
		t.Fatalf("failed to get TLS route: %v", err)
	}
	if len(route.Spec.Hostnames) != 1 || route.Spec.Hostnames[0] != hostname {
		t.Errorf("expected hostnames [%s], got %v", hostname, route.Spec.Hostnames)
	}
	if route.Spec.BackendServiceRef != lb.BackendServiceRef(svcName) {
		t.Errorf("expected backend service ref %s, got %s", lb.BackendServiceRef(svcName), route.Spec.BackendServiceRef)
	}

	t.Logf("Listing TLS routes")
	routes, err := lb.TLSRoutes().List(ctx)
	if err != nil {
		t.Fatalf("failed to list TLS routes: %v", err)
	}
	e2etest.AssertInList(t, routes.Items, routeName,
		func(r lbtypes.Tlsroute) string { return r.Metadata.Id }, "TLS route")

	// --- LoadBalancer with a TLS listener ---
	listenerName := "tls"
	routeRefs := []string{lb.TLSRouteRef(routeName)}
	t.Logf("Creating load balancer: %s", lbName)
	if _, err := loadbalancer.NewLoadBalancerBuilder(lbName).
		WithPublicIPRef(string(readyIP.Ref())).
		WithListener(lbtypes.LoadbalancerSpecListenersItem{
			Name:      &listenerName,
			Port:      443,
			Protocol:  lbtypes.TLS,
			RouteRefs: &routeRefs,
		}).
		Create(ctx, lb.LoadBalancers()); err != nil {
		t.Fatalf("failed to create load balancer: %v", err)
	}
	if _, err := lb.LoadBalancers().WaitForReady(ctx, lbName, lbReadyTimeout); err != nil {
		t.Fatalf("load balancer never became ready: %v", err)
	}

	t.Logf("Waiting for TLS route to be ready...")
	readyRoute, err := lb.TLSRoutes().WaitForReady(ctx, routeName, tlsRouteTimeout)
	if err != nil {
		t.Fatalf("TLS route never became ready: %v", err)
	}
	if !loadbalancer.IsTLSRouteReady(readyRoute) {
		t.Error("expected TLS route to report ready")
	}

	// --- TLS traffic: the route's server name reaches the VM's own certificate ---
	t.Logf("Checking TLS passthrough to %s with server name %s", ipAddr, hostname)
	waitForBackendCert(t, ctx, ipAddr, hostname, vmName)

	// --- A server name that matches no route cannot complete the handshake ---
	if cn, err := backendCertName(ctx, ipAddr, "unmatched.example.test"); err == nil {
		t.Errorf("TLS handshake with an unmatched server name succeeded (certificate %q)", cn)
	}

	// --- Teardown of the resources this test is about; the rest is cleaned up above ---
	t.Logf("Deleting load balancer: %s", lbName)
	if err := lb.LoadBalancers().Delete(ctx, lbName); err != nil {
		t.Fatalf("failed to delete load balancer: %v", err)
	}
	if err := lb.LoadBalancers().WaitForDeleted(ctx, lbName, deleteTimeout); err != nil {
		t.Fatalf("load balancer not deleted in time: %v", err)
	}
	lbDeleted = true

	t.Logf("Deleting TLS route: %s", routeName)
	if err := lb.TLSRoutes().Delete(ctx, routeName); err != nil {
		t.Fatalf("failed to delete TLS route: %v", err)
	}
	if err := lb.TLSRoutes().WaitForDeleted(ctx, routeName, deleteTimeout); err != nil {
		t.Fatalf("TLS route not deleted in time: %v", err)
	}
	routeDeleted = true

	t.Log("LoadBalancer TLS passthrough E2E test completed successfully")
}

// backendCertName completes a TLS handshake with ip:443 using the given server
// name and returns the common name of the certificate the peer presented.
func backendCertName(ctx context.Context, ip, serverName string) (string, error) {
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 10 * time.Second},
		// The backend certificate is self-signed; the caller checks its common name instead.
		Config: &tls.Config{InsecureSkipVerify: true, ServerName: serverName},
	}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip, "443"))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return "", fmt.Errorf("no peer certificate")
	}
	return certs[0].Subject.CommonName, nil
}

// waitForBackendCert polls until a TLS connection with the given server name
// presents a certificate with the wanted common name.
func waitForBackendCert(t *testing.T, ctx context.Context, ip, serverName, wantCN string) {
	t.Helper()
	deadline := time.Now().Add(tlsPassthroughWait)
	var last string
	for time.Now().Before(deadline) {
		cn, err := backendCertName(ctx, ip, serverName)
		switch {
		case err != nil:
			last = err.Error()
		case cn == wantCN:
			t.Logf("TLS passthrough OK, backend certificate %s", cn)
			return
		default:
			last = fmt.Sprintf("certificate %q", cn)
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Second):
		}
	}
	t.Fatalf("server name %s never reached the certificate of %s (last: %s)", serverName, wantCN, last)
}
