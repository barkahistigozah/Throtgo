package network

import (
	"context"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type routeInfo struct {
	gateway   string
	ifaceName string
	ifaceIP   string
}

func Interfaces(ctx context.Context) ([]Interface, error) {
	routes := defaultRoutes(ctx)
	routeByIP := map[string]routeInfo{}
	routeByName := map[string]routeInfo{}
	for _, route := range routes {
		if route.ifaceIP != "" {
			routeByIP[route.ifaceIP] = route
		}
		if route.ifaceName != "" {
			routeByName[route.ifaceName] = route
		}
	}

	systemInterfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}

	out := make([]Interface, 0, len(systemInterfaces))
	for _, item := range systemInterfaces {
		if item.Flags&net.FlagUp == 0 || item.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := item.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			ip, ipNet := ipv4FromAddr(addr)
			if ip == nil || ip.IsLoopback() {
				continue
			}

			ones, _ := ipNet.Mask.Size()
			result := Interface{
				Name:         item.Name,
				HardwareAddr: strings.ToLower(item.HardwareAddr.String()),
				IPv4:         ip.String(),
				CIDR:         ip.String() + "/" + itoa(ones),
				IsWireless:   looksWireless(item.Name),
			}

			if route, ok := routeByIP[result.IPv4]; ok {
				result.Gateway = route.gateway
				result.IsDefault = true
			} else if route, ok := routeByName[item.Name]; ok {
				result.Gateway = route.gateway
				result.IsDefault = true
			}

			out = append(out, result)
		}
	}

	return out, nil
}

func SelectInterface(ctx context.Context, name string) (Interface, error) {
	interfaces, err := Interfaces(ctx)
	if err != nil {
		return Interface{}, err
	}
	if len(interfaces) == 0 {
		return Interface{}, ErrNoInterface
	}

	if name != "" {
		for _, iface := range interfaces {
			if iface.Name == name {
				return iface, nil
			}
		}
		return Interface{}, ErrInterfaceNotFound
	}

	for _, iface := range interfaces {
		if iface.IsDefault && iface.IsWireless {
			return iface, nil
		}
	}
	for _, iface := range interfaces {
		if iface.IsDefault {
			return iface, nil
		}
	}
	for _, iface := range interfaces {
		if iface.IsWireless {
			return iface, nil
		}
	}
	return interfaces[0], nil
}

func defaultRoutes(ctx context.Context) []routeInfo {
	switch runtime.GOOS {
	case "windows":
		return windowsDefaultRoutes(ctx)
	case "linux":
		return linuxDefaultRoutes(ctx)
	default:
		return nil
	}
}

func windowsDefaultRoutes(ctx context.Context) []routeInfo {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "route", "print", "-4").Output()
	if err != nil {
		return nil
	}

	routes := []routeInfo{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "0.0.0.0" || fields[1] != "0.0.0.0" {
			continue
		}
		if net.ParseIP(fields[2]) == nil || net.ParseIP(fields[3]) == nil {
			continue
		}
		routes = append(routes, routeInfo{gateway: fields[2], ifaceIP: fields[3]})
	}
	return routes
}

func linuxDefaultRoutes(ctx context.Context) []routeInfo {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "ip", "route", "show", "default").Output()
	if err != nil {
		return nil
	}

	routes := []routeInfo{}
	gatewayPattern := regexp.MustCompile(`\bvia\s+(\S+)`)
	devPattern := regexp.MustCompile(`\bdev\s+(\S+)`)
	srcPattern := regexp.MustCompile(`\bsrc\s+(\S+)`)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		route := routeInfo{}
		if match := gatewayPattern.FindStringSubmatch(line); len(match) == 2 {
			route.gateway = match[1]
		}
		if match := devPattern.FindStringSubmatch(line); len(match) == 2 {
			route.ifaceName = match[1]
		}
		if match := srcPattern.FindStringSubmatch(line); len(match) == 2 {
			route.ifaceIP = match[1]
		}
		if route.gateway != "" {
			routes = append(routes, route)
		}
	}
	return routes
}

func ipv4FromAddr(addr net.Addr) (net.IP, *net.IPNet) {
	ipNet, ok := addr.(*net.IPNet)
	if !ok {
		return nil, nil
	}
	ip := ipNet.IP.To4()
	if ip == nil {
		return nil, nil
	}
	return ip, ipNet
}

func looksWireless(name string) bool {
	name = strings.ToLower(name)
	markers := []string{"wi-fi", "wifi", "wlan", "wireless", "wl"}
	for _, marker := range markers {
		if strings.Contains(name, marker) {
			return true
		}
	}
	return false
}
