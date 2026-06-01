package network

import (
	"context"
	"encoding/binary"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

func Scan(ctx context.Context, ifaceName string) (ScanResult, error) {
	iface, err := SelectInterface(ctx, ifaceName)
	if err != nil {
		return ScanResult{}, err
	}

	hosts, limited, err := hostsForInterface(iface)
	if err != nil {
		return ScanResult{}, err
	}

	pingSweep(ctx, hosts, iface.IPv4)
	arpEntries := readARPTable(ctx, iface)

	deviceByIP := map[string]Device{}
	for _, entry := range arpEntries {
		if !isUsefulDevice(entry, iface) {
			continue
		}
		entry.Vendor = "Unknown"
		entry.DeviceType = "Device"
		entry.IsGateway = entry.IP == iface.Gateway
		entry.IsLocal = entry.IP == iface.IPv4
		deviceByIP[entry.IP] = entry
	}

	if iface.Gateway != "" {
		gateway := deviceByIP[iface.Gateway]
		gateway.IP = iface.Gateway
		gateway.Vendor = "Gateway"
		gateway.DeviceType = "Router"
		gateway.IsGateway = true
		deviceByIP[iface.Gateway] = gateway
	}

	local := deviceByIP[iface.IPv4]
	local.IP = iface.IPv4
	local.MAC = firstNonEmpty(local.MAC, iface.HardwareAddr)
	local.Vendor = "This laptop"
	local.DeviceType = "Laptop"
	local.IsLocal = true
	deviceByIP[iface.IPv4] = local

	devices := make([]Device, 0, len(deviceByIP))
	for _, device := range deviceByIP {
		if device.DeviceType == "" {
			device.DeviceType = "Device"
		}
		devices = append(devices, device)
	}

	devices = enrichDevices(ctx, devices, iface)
	sort.Slice(devices, func(i, j int) bool {
		return ipLess(devices[i].IP, devices[j].IP)
	})

	return ScanResult{
		Interface:       iface,
		Devices:         devices,
		ScannedHosts:    len(hosts),
		RangeWasLimited: limited,
	}, nil
}

func hostsForInterface(iface Interface) ([]string, bool, error) {
	ip := net.ParseIP(iface.IPv4).To4()
	if ip == nil {
		return nil, false, ErrNoInterface
	}
	_, ipNet, err := net.ParseCIDR(iface.CIDR)
	if err != nil {
		return nil, false, err
	}

	ones, bits := ipNet.Mask.Size()
	total := 1 << uint(bits-ones)
	limited := false
	if bits != 32 || total <= 0 || total > 256 {
		ipNet = &net.IPNet{IP: ip.Mask(net.CIDRMask(24, 32)), Mask: net.CIDRMask(24, 32)}
		total = 256
		limited = true
	}

	start := binary.BigEndian.Uint32(ipNet.IP.To4())
	hosts := make([]string, 0, total)
	for offset := uint32(1); offset < uint32(total)-1; offset++ {
		candidate := make(net.IP, 4)
		binary.BigEndian.PutUint32(candidate, start+offset)
		if !candidate.Equal(ip) {
			hosts = append(hosts, candidate.String())
		}
	}
	return hosts, limited, nil
}

func pingSweep(ctx context.Context, hosts []string, localIP string) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 64)
	for _, host := range hosts {
		host := host
		if host == localIP {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			pingHost(ctx, host)
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-ctx.Done():
	case <-done:
	}
}

func pingHost(ctx context.Context, ip string) {
	pingCtx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(pingCtx, "ping", "-n", "1", "-w", "350", ip)
	} else {
		cmd = exec.CommandContext(pingCtx, "ping", "-c", "1", "-W", "1", ip)
	}
	_ = cmd.Run()
}

func readARPTable(ctx context.Context, iface Interface) []Device {
	switch runtime.GOOS {
	case "windows":
		return readWindowsARP(ctx, iface)
	case "linux":
		return readLinuxARP(ctx, iface)
	default:
		return readGenericARP(ctx, iface)
	}
}

func readWindowsARP(ctx context.Context, iface Interface) []Device {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "arp", "-a").Output()
	if err != nil {
		return nil
	}

	re := regexp.MustCompile(`^\s*(\d+\.\d+\.\d+\.\d+)\s+([0-9a-fA-F-]{17})\s+(\w+)`)
	devices := []Device{}
	inSelectedInterface := false
	interfaceHeader := regexp.MustCompile(`Interface:\s+(\d+\.\d+\.\d+\.\d+)`)
	for _, line := range strings.Split(string(out), "\n") {
		if match := interfaceHeader.FindStringSubmatch(line); len(match) == 2 {
			inSelectedInterface = match[1] == iface.IPv4
			continue
		}
		if !inSelectedInterface {
			continue
		}
		match := re.FindStringSubmatch(line)
		if len(match) != 4 {
			continue
		}
		mac := strings.ToLower(strings.ReplaceAll(match[2], "-", ":"))
		devices = append(devices, Device{IP: match[1], MAC: mac})
	}
	return devices
}

func readLinuxARP(ctx context.Context, iface Interface) []Device {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "ip", "neigh", "show", "dev", iface.Name).Output()
	if err != nil {
		return readGenericARP(ctx, iface)
	}

	devices := []Device{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}
		ip := fields[0]
		mac := ""
		for i, field := range fields {
			if field == "lladdr" && i+1 < len(fields) {
				mac = strings.ToLower(fields[i+1])
				break
			}
		}
		if mac != "" {
			devices = append(devices, Device{IP: ip, MAC: mac})
		}
	}
	return devices
}

func readGenericARP(ctx context.Context, iface Interface) []Device {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "arp", "-a").Output()
	if err != nil {
		return nil
	}

	re := regexp.MustCompile(`\(?(\d+\.\d+\.\d+\.\d+)\)?\s+(?:at\s+)?([0-9a-fA-F:-]{17})`)
	devices := []Device{}
	for _, line := range strings.Split(string(out), "\n") {
		match := re.FindStringSubmatch(line)
		if len(match) != 3 {
			continue
		}
		mac := strings.ToLower(strings.ReplaceAll(match[2], "-", ":"))
		devices = append(devices, Device{IP: match[1], MAC: mac})
	}
	return devices
}

func isUsefulDevice(device Device, iface Interface) bool {
	if net.ParseIP(device.IP) == nil || device.MAC == "" {
		return false
	}
	if strings.HasPrefix(device.IP, "224.") || strings.HasPrefix(device.IP, "239.") || device.IP == "255.255.255.255" {
		return false
	}
	if device.MAC == "ff:ff:ff:ff:ff:ff" || strings.HasPrefix(device.MAC, "01:00:5e") {
		return false
	}
	_, ipNet, err := net.ParseCIDR(iface.CIDR)
	if err != nil {
		return true
	}
	return ipNet.Contains(net.ParseIP(device.IP))
}

func ipLess(a, b string) bool {
	aIP := net.ParseIP(a).To4()
	bIP := net.ParseIP(b).To4()
	if aIP == nil || bIP == nil {
		return a < b
	}
	return binary.BigEndian.Uint32(aIP) < binary.BigEndian.Uint32(bIP)
}
