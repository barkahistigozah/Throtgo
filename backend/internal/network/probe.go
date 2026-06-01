package network

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var deviceProbePorts = []int{22, 80, 139, 443, 445, 554, 5555, 5357, 7000, 8008, 8080, 9100, 62078}

type hostProbe struct {
	Hostname  string
	TTL       int
	OpenPorts []int
}

func enrichDevices(ctx context.Context, devices []Device, iface Interface) []Device {
	out := make([]Device, len(devices))
	copy(out, devices)

	var wg sync.WaitGroup
	sem := make(chan struct{}, 24)
	for i := range out {
		i := i
		select {
		case <-ctx.Done():
			return out
		case sem <- struct{}{}:
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			out[i] = enrichDevice(ctx, out[i], iface)
		}()
	}
	wg.Wait()
	return out
}

func enrichDevice(ctx context.Context, device Device, iface Interface) Device {
	if device.IsGateway {
		device.Vendor = firstNonEmpty(device.Vendor, "Gateway")
		device.DeviceType = "Router"
		return device
	}
	if device.IsLocal {
		device.Vendor = "This laptop"
		device.DeviceType = "Laptop"
		device.Hostname = firstNonEmpty(device.Hostname, localHostname())
		return device
	}

	if vendor := vendorFromMAC(device.MAC); vendor != "" {
		device.Vendor = vendor
	} else if isPrivateMAC(device.MAC) {
		device.Vendor = "Private MAC"
	} else {
		device.Vendor = firstNonEmpty(device.Vendor, "Unknown")
	}

	probe := probeHost(ctx, device.IP)
	device.Hostname = firstNonEmpty(device.Hostname, probe.Hostname)
	device.OpenPorts = probe.OpenPorts
	device.OSHint = osHintFromTTL(probe.TTL)
	device.DeviceType = classifyDevice(device, probe)
	return device
}

func probeHost(ctx context.Context, ip string) hostProbe {
	probeCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
	defer cancel()

	hostname, ttl := pingProbe(probeCtx, ip)
	if hostname == "" {
		hostname = reverseDNS(probeCtx, ip)
	}
	if hostname == "" && runtime.GOOS == "windows" {
		hostname = netBIOSName(probeCtx, ip)
	}

	return hostProbe{
		Hostname:  cleanHostname(hostname),
		TTL:       ttl,
		OpenPorts: probeOpenPorts(probeCtx, ip),
	}
}

func pingProbe(ctx context.Context, ip string) (string, int) {
	pingCtx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(pingCtx, "ping", "-a", "-n", "1", "-w", "450", ip)
	} else {
		cmd = exec.CommandContext(pingCtx, "ping", "-c", "1", "-W", "1", ip)
	}

	out, err := cmd.CombinedOutput()
	if err != nil && len(out) == 0 {
		return "", 0
	}
	text := string(out)
	return hostnameFromPing(text, ip), ttlFromPing(text)
}

func hostnameFromPing(text, ip string) string {
	if runtime.GOOS == "windows" {
		re := regexp.MustCompile(`(?i)Pinging\s+([^\s\[]+)\s+\[` + regexp.QuoteMeta(ip) + `\]`)
		if match := re.FindStringSubmatch(text); len(match) == 2 && match[1] != ip {
			return match[1]
		}
		return ""
	}

	re := regexp.MustCompile(`(?i)PING\s+([^\s(]+)\s+\(` + regexp.QuoteMeta(ip) + `\)`)
	if match := re.FindStringSubmatch(text); len(match) == 2 && match[1] != ip {
		return match[1]
	}
	return ""
}

func ttlFromPing(text string) int {
	re := regexp.MustCompile(`(?i)\bttl[=\s](\d+)`)
	match := re.FindStringSubmatch(text)
	if len(match) != 2 {
		return 0
	}
	ttl, _ := strconv.Atoi(match[1])
	return ttl
}

func reverseDNS(ctx context.Context, ip string) string {
	names, err := net.DefaultResolver.LookupAddr(ctx, ip)
	if err != nil || len(names) == 0 {
		return ""
	}
	return names[0]
}

func netBIOSName(ctx context.Context, ip string) string {
	nbtCtx, cancel := context.WithTimeout(ctx, 850*time.Millisecond)
	defer cancel()

	out, err := exec.CommandContext(nbtCtx, "nbtstat", "-A", ip).CombinedOutput()
	if err != nil && len(out) == 0 {
		return ""
	}

	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, "<00>") || !strings.Contains(strings.ToUpper(line), "UNIQUE") {
			continue
		}
		name := strings.TrimSpace(strings.Split(line, "<")[0])
		if name != "" && !strings.HasPrefix(name, "__") {
			return name
		}
	}
	return ""
}

func probeOpenPorts(ctx context.Context, ip string) []int {
	var wg sync.WaitGroup
	var mu sync.Mutex
	open := []int{}
	sem := make(chan struct{}, 8)

	for _, port := range deviceProbePorts {
		port := port
		select {
		case <-ctx.Done():
			return open
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			dialer := net.Dialer{Timeout: 220 * time.Millisecond}
			conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip, fmt.Sprintf("%d", port)))
			if err != nil {
				return
			}
			_ = conn.Close()

			mu.Lock()
			open = append(open, port)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Ints(open)
	return open
}

func classifyDevice(device Device, probe hostProbe) string {
	blob := strings.ToLower(strings.Join([]string{device.Hostname, device.Vendor, device.MAC}, " "))

	switch {
	case containsAny(blob, "iphone", "ipad", "ios"):
		return "iPhone/iPad"
	case containsAny(blob, "android", "redmi", "xiaomi", "poco", "oppo", "vivo", "realme", "samsung", "galaxy", "huawei", "honor", "infinix", "tecno"):
		return "Phone"
	case containsAny(blob, "desktop", "laptop", "pc-", "win-", "thinkpad", "macbook", "imac"):
		return "Computer"
	case containsAny(blob, "printer", "epson", "canon", "brother"):
		return "Printer"
	case containsAny(blob, "tv", "chromecast", "roku", "androidtv", "airplay"):
		return "TV/Media"
	case containsAny(blob, "camera", "cctv", "cam-"):
		return "Camera"
	}

	ports := map[int]bool{}
	for _, port := range probe.OpenPorts {
		ports[port] = true
	}

	switch {
	case ports[62078]:
		return "iPhone/iPad"
	case ports[5555]:
		return "Android"
	case ports[9100]:
		return "Printer"
	case ports[445] || ports[139] || ports[5357]:
		return "Windows PC/NAS"
	case ports[7000] || ports[8008]:
		return "Media device"
	case ports[554]:
		return "Camera/Media"
	case ports[22] && (ports[80] || ports[443]):
		return "Router/IoT"
	case ports[22]:
		return "Linux/Unix"
	case ports[80] || ports[443] || ports[8080]:
		return "Web device"
	}

	if isPrivateMAC(device.MAC) {
		if probe.TTL > 0 && probe.TTL <= 70 {
			return "Phone/tablet"
		}
		return "Private Wi-Fi"
	}

	switch {
	case probe.TTL >= 120 && probe.TTL <= 130:
		return "Windows/PC"
	case probe.TTL > 0 && probe.TTL <= 70:
		return "Linux/Mobile"
	case probe.TTL >= 240:
		return "Network device"
	default:
		return "Device"
	}
}

func osHintFromTTL(ttl int) string {
	switch {
	case ttl >= 120 && ttl <= 130:
		return "Windows-like"
	case ttl > 0 && ttl <= 70:
		return "Unix/mobile-like"
	case ttl >= 240:
		return "Network appliance-like"
	default:
		return ""
	}
}

func cleanHostname(value string) string {
	value = strings.TrimSpace(strings.TrimSuffix(value, "."))
	if value == "" {
		return ""
	}
	if i := strings.Index(value, "."); i > 0 {
		return value[:i]
	}
	return value
}

func localHostname() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}
	return name
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func isPrivateMAC(mac string) bool {
	mac = strings.TrimSpace(mac)
	if len(mac) < 2 {
		return false
	}
	firstByte, err := strconv.ParseUint(mac[:2], 16, 8)
	if err != nil {
		return false
	}
	return firstByte&0x02 != 0
}

func vendorFromMAC(mac string) string {
	prefix := strings.ToLower(mac)
	if len(prefix) < 8 {
		return ""
	}
	prefix = strings.ReplaceAll(prefix[:8], "-", ":")
	vendors := map[string]string{
		"00:1a:11": "Google",
		"00:1d:d8": "Microsoft",
		"00:50:f2": "Microsoft",
		"00:9a:cd": "Huawei",
		"04:cf:8c": "Samsung",
		"08:00:27": "VirtualBox",
		"18:65:90": "Apple",
		"1c:1b:b5": "Samsung",
		"20:47:da": "Apple",
		"24:a0:74": "Apple",
		"28:6a:ba": "Apple",
		"2c:f0:5d": "Samsung",
		"30:07:4d": "Samsung",
		"34:ab:37": "Apple",
		"3c:5a:b4": "Google",
		"44:65:0d": "Amazon",
		"48:60:5f": "Apple",
		"50:c7:bf": "TP-Link",
		"5c:cf:7f": "Espressif",
		"64:16:66": "Samsung",
		"68:3e:34": "Apple",
		"70:3e:ac": "Apple",
		"74:da:38": "Edimax",
		"78:4f:43": "Apple",
		"84:38:35": "Apple",
		"8c:85:90": "Apple",
		"90:48:9a": "Apple",
		"a0:02:dc": "Amazon",
		"a4:77:33": "Google",
		"ac:37:43": "HTC",
		"b0:be:83": "Apple",
		"b4:f0:ab": "Apple",
		"c0:bd:d1": "Samsung",
		"c8:3a:35": "Tenda",
		"d0:03:4b": "Apple",
		"d8:bb:2c": "Apple",
		"dc:a6:32": "Raspberry Pi",
		"e0:cb:bc": "ASUS",
		"ec:1f:72": "Samsung",
		"f0:18:98": "Apple",
		"f4:f5:d8": "Google",
	}
	return vendors[prefix]
}
