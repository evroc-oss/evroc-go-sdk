// Copyright 2026 evroc
// SPDX-License-Identifier: Apache-2.0

// Deploys two VMs that terminate TLS themselves behind one load balancer
// address, and routes each connection by the server name (SNI) the client
// sends:
//
//   - app.example.test    -> sdk-tls-vm-a
//   - *.example.test      -> sdk-tls-vm-b
//
// The listener uses the TLS protocol, so the load balancer passes the
// encrypted connection through without a certificate of its own. Each VM
// presents its own self-signed certificate, which is how you can tell which
// one answered.
//
// Usage:
//
//	go run main.go            # Create all resources
//	go run main.go destroy    # Destroy all resources
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	evroc "github.com/evroc-oss/evroc-go-sdk"
	"github.com/evroc-oss/evroc-go-sdk/compute"
	"github.com/evroc-oss/evroc-go-sdk/loadbalancer"
	"github.com/evroc-oss/evroc-go-sdk/networking"
	lbtypes "github.com/evroc-oss/evroc-go-sdk/types/loadbalancer"
)

const (
	sgName      = "sdk-tls-sg"
	ipName      = "sdk-tls-ip"
	lbName      = "sdk-tls-lb"
	lbSubnet    = "10.0.0.0/8" // LB traffic to backends comes from this private range
	backendPort = 8443
	diskSize    = 50
	vmType      = "c1a.s" // 2 vCPUs, 4GB RAM
)

// Each backend gets its own pool, backend service and TLS route.
var backends = []struct {
	vm       string
	disk     string
	zone     string
	pool     string
	service  string
	route    string
	hostname string
}{
	{"sdk-tls-vm-a", "sdk-tls-disk-a", "a", "sdk-tls-pool-a", "sdk-tls-svc-a", "sdk-tls-route-a", "app.example.test"},
	{"sdk-tls-vm-b", "sdk-tls-disk-b", "b", "sdk-tls-pool-b", "sdk-tls-svc-b", "sdk-tls-route-b", "*.example.test"},
}

func main() {
	ctx := context.Background()

	client, err := evroc.NewFromEnv(ctx)
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}

	mode := ""
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch mode {
	case "destroy":
		destroy(ctx, client)
	case "":
		create(ctx, client)
	default:
		log.Fatalf("Unknown mode %q (use destroy)", mode)
	}
}

func create(ctx context.Context, client *evroc.Client) {
	fmt.Println("=== Creating a TLS Passthrough Load Balancer ===")
	fmt.Println()

	// Step 1: Security group
	fmt.Println("Step 1: Creating security group...")
	sg, err := client.Networking().SecurityGroups().Create(ctx,
		networking.NewSecurityGroupBuilder(sgName).
			AllowIngressRule("tls", "TCP", backendPort, 0, lbSubnet).
			AllowAllEgress().
			Build(),
	)
	if err != nil {
		log.Fatalf("Failed to create security group: %v", err)
	}
	fmt.Printf("  Created: %s\n\n", sg.Metadata.Id)

	// Step 2: Public IP for the load balancer
	fmt.Println("Step 2: Creating public IP for load balancer...")
	if _, err := client.Networking().PublicIPs().Create(ctx, networking.NewPublicIPBuilder(ipName).Build()); err != nil {
		log.Fatalf("Failed to create public IP: %v", err)
	}
	readyIP, err := client.Networking().PublicIPs().WaitForReady(ctx, ipName, 2*time.Minute)
	if err != nil {
		log.Fatalf("Public IP never became ready: %v", err)
	}
	ipAddress := networking.GetPublicIPAddress(readyIP)
	fmt.Printf("  Allocated: %s\n\n", ipAddress)

	// Step 3: Boot disks
	fmt.Println("Step 3: Creating boot disks...")
	for _, b := range backends {
		if _, err := client.Compute().Disks().Create(ctx,
			compute.NewDiskBuilder(b.disk).
				WithImage(string(compute.DiskImageUbuntuMinimal2404)).
				WithSizeGB(diskSize).
				WithZone(b.zone).
				Build(),
		); err != nil {
			log.Fatalf("Failed to create disk %s: %v", b.disk, err)
		}
	}
	for _, b := range backends {
		if _, err := client.Compute().Disks().WaitForReady(ctx, b.disk, 5*time.Minute); err != nil {
			log.Fatalf("Disk %s never became ready: %v", b.disk, err)
		}
	}
	fmt.Println("  All disks ready")
	fmt.Println()

	// Step 4: VMs that serve TLS with their own certificate
	fmt.Println("Step 4: Creating VMs that terminate TLS...")
	vmRefs := make([]string, len(backends))
	for i, b := range backends {
		created, err := client.Compute().VirtualMachines().Create(ctx,
			compute.NewVirtualMachineBuilder(b.vm).
				WithBootDisk(client.Compute().DiskRef(b.disk)).
				WithVMInstanceType(vmType).
				WithSecurityGroup(sg.Ref()).
				WithCloudInit(makeCloudInit(b.vm)).
				WithSubnet(client.Compute().DefaultSubnetRef(b.zone)).
				WithZone(b.zone).
				Build())
		if err != nil {
			log.Fatalf("Failed to create VM %s: %v", b.vm, err)
		}
		vmRefs[i] = string(created.Ref())
	}
	for _, b := range backends {
		if _, err := client.Compute().VirtualMachines().WaitForReady(ctx, b.vm, 5*time.Minute); err != nil {
			log.Fatalf("VM %s never became ready: %v", b.vm, err)
		}
		fmt.Printf("  Ready: %s (zone %s)\n", b.vm, b.zone)
	}
	fmt.Println()

	// Step 5: One pool, backend service and TLS route per backend
	fmt.Println("Step 5: Creating backend services and TLS routes...")
	lb := client.LoadBalancer()
	routeRefs := make([]string, len(backends))
	for i, b := range backends {
		if _, err := loadbalancer.NewBackendPoolBuilder(b.pool).
			WithBackendRefs([]string{vmRefs[i]}).
			Create(ctx, lb.BackendPools()); err != nil {
			log.Fatalf("Failed to create backend pool %s: %v", b.pool, err)
		}
		if _, err := loadbalancer.NewBackendServiceBuilder(b.service).
			WithPort(backendPort).
			WithIPProtocol(lbtypes.IPv4).
			WithBackendPoolRef(lb.BackendPoolRef(b.pool)).
			WithTCPHealthCheck().
			Create(ctx, lb.BackendServices()); err != nil {
			log.Fatalf("Failed to create backend service %s: %v", b.service, err)
		}
		// A TLS route sends connections whose server name matches one of its
		// hostnames to a backend service. An exact hostname wins over a wildcard.
		if _, err := loadbalancer.NewTLSRouteBuilder(b.route).
			WithHostnames(b.hostname).
			WithBackendServiceRef(lb.BackendServiceRef(b.service)).
			Create(ctx, lb.TLSRoutes()); err != nil {
			log.Fatalf("Failed to create TLS route %s: %v", b.route, err)
		}
		routeRefs[i] = lb.TLSRouteRef(b.route)
		fmt.Printf("  %s -> %s\n", b.hostname, b.vm)
	}
	fmt.Println()

	// Step 6: Load balancer with a TLS listener. It takes no certificate,
	// because the backends terminate TLS.
	fmt.Println("Step 6: Creating load balancer...")
	listenerName := "tls"
	if _, err := loadbalancer.NewLoadBalancerBuilder(lbName).
		WithPublicIPRef(string(readyIP.Ref())).
		WithListener(lbtypes.LoadbalancerSpecListenersItem{
			Name:      &listenerName,
			Port:      443,
			Protocol:  lbtypes.TLS,
			RouteRefs: &routeRefs,
		}).
		Create(ctx, lb.LoadBalancers()); err != nil {
		log.Fatalf("Failed to create load balancer: %v", err)
	}
	if _, err := lb.LoadBalancers().WaitForReady(ctx, lbName, 5*time.Minute); err != nil {
		log.Fatalf("Load balancer never became ready: %v", err)
	}
	for _, b := range backends {
		if _, err := lb.TLSRoutes().WaitForReady(ctx, b.route, 3*time.Minute); err != nil {
			log.Fatalf("TLS route %s never became ready: %v", b.route, err)
		}
	}
	fmt.Printf("  Ready: %s\n", lbName)

	fmt.Printf("\n=== Ready: %s:443 ===\n", ipAddress)
	fmt.Println("Each backend presents its own certificate; the subject shows which one answered:")
	fmt.Printf("  openssl s_client -connect %s:443 -servername app.example.test </dev/null 2>/dev/null | grep subject\n", ipAddress)
	fmt.Printf("  openssl s_client -connect %s:443 -servername other.example.test </dev/null 2>/dev/null | grep subject\n", ipAddress)
	fmt.Println("Note: cloud-init takes ~1 min after the VMs are ready.")
	fmt.Println("To destroy: go run main.go destroy")
}

// makeCloudInit generates a cloud-init that serves TLS on the backend port
// with a self-signed certificate whose common name is the VM name.
func makeCloudInit(vmName string) string {
	return fmt.Sprintf(`#cloud-config
runcmd:
  - openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj /CN=%s -keyout /tmp/backend.key -out /tmp/backend.crt
  - nohup openssl s_server -accept %d -cert /tmp/backend.crt -key /tmp/backend.key -www &
`, vmName, backendPort)
}

func destroy(ctx context.Context, client *evroc.Client) {
	fmt.Println("=== Destroying the TLS Passthrough Load Balancer ===")
	fmt.Println()

	lb := client.LoadBalancer()
	timeout := 2 * time.Minute

	fmt.Println("Deleting load balancer...")
	lb.LoadBalancers().Delete(ctx, lbName)
	lb.LoadBalancers().WaitForDeleted(ctx, lbName, timeout)

	fmt.Println("Deleting TLS routes, backend services and pools...")
	for _, b := range backends {
		lb.TLSRoutes().Delete(ctx, b.route)
		lb.TLSRoutes().WaitForDeleted(ctx, b.route, timeout)
		lb.BackendServices().Delete(ctx, b.service)
		lb.BackendServices().WaitForDeleted(ctx, b.service, timeout)
		lb.BackendPools().Delete(ctx, b.pool)
		lb.BackendPools().WaitForDeleted(ctx, b.pool, timeout)
	}

	fmt.Println("Deleting VMs...")
	for _, b := range backends {
		if err := client.Compute().VirtualMachines().Delete(ctx, b.vm); err != nil {
			log.Printf("  Failed (may not exist): %v", err)
		}
	}
	for _, b := range backends {
		if err := client.Compute().VirtualMachines().WaitForDeleted(ctx, b.vm, timeout); err != nil {
			log.Printf("  Warning: %v", err)
		}
	}

	fmt.Println("Deleting disks...")
	for _, b := range backends {
		if err := client.Compute().Disks().Delete(ctx, b.disk); err != nil {
			log.Printf("  Failed (may not exist): %v", err)
		}
	}

	fmt.Printf("Deleting public IP %s...\n", ipName)
	if err := client.Networking().PublicIPs().Delete(ctx, ipName); err != nil {
		log.Printf("  Failed (may not exist): %v", err)
	}

	fmt.Printf("Deleting security group %s...\n", sgName)
	if err := client.Networking().SecurityGroups().Delete(ctx, sgName); err != nil {
		log.Printf("  Failed (may not exist): %v", err)
	}

	fmt.Println("\n=== Cleanup Complete ===")
}
