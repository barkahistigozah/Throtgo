package throttle

import (
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func DetectCapabilities() Capabilities {
	switch runtime.GOOS {
	case "linux":
		return linuxCapabilities()
	case "windows":
		return windowsCapabilities()
	default:
		return Capabilities{
			OS:              runtime.GOOS,
			Mode:            "unsupported",
			NeedsRoot:       true,
			RecommendedHost: "Windows with Administrator privileges or Linux with root privileges",
			Reason:          "Traffic shaping is not implemented for " + runtime.GOOS + ".",
		}
	}
}

func linuxCapabilities() Capabilities {
	deps := []Dependency{
		{Name: "tc", Found: toolExists("tc"), InstallHint: "iproute2"},
		{Name: "arpspoof", Found: toolExists("arpspoof"), InstallHint: "dsniff"},
	}

	capability := Capabilities{
		OS:              runtime.GOOS,
		Mode:            "linux-tc-arp",
		NeedsRoot:       true,
		IsRoot:          isRoot(),
		Dependencies:    deps,
		RecommendedHost: "Linux host connected directly to the target Wi-Fi/LAN",
	}

	if !capability.IsRoot {
		capability.Reason = "Run the backend as root so it can enable IP forwarding, run tc, and send ARP spoofing packets."
		return capability
	}
	for _, dep := range deps {
		if !dep.Found {
			capability.Reason = "Install missing network tools before starting a limit session."
			return capability
		}
	}

	capability.LimitSupported = true
	return capability
}

func windowsCapabilities() Capabilities {
	deps := []Dependency{
		{Name: "NetQos", Found: powershellCmdletExists("New-NetQosPolicy"), InstallHint: "Windows NetQos PowerShell module"},
		{Name: "Administrator", Found: isRoot(), InstallHint: "Run PowerShell, Terminal, or Codex as Administrator"},
	}
	capability := Capabilities{
		OS:              runtime.GOOS,
		Mode:            "windows-qos",
		NeedsRoot:       true,
		IsRoot:          isRoot(),
		Dependencies:    deps,
		RecommendedHost: "Windows host running as Administrator. For another device's internet traffic, route that device through this laptop using Mobile Hotspot, ICS, bridge, or another forwarding setup.",
		Warning:         "Windows mode creates per-IP QoS throttling policies. It limits traffic that passes through this Windows host; devices that continue talking directly to the router will not be fully shaped.",
	}

	if !deps[0].Found {
		capability.Reason = "Windows NetQos PowerShell cmdlets are not available on this host."
		return capability
	}
	if !capability.IsRoot {
		capability.Reason = "Run the backend as Administrator so Throtgo can create and remove Windows QoS policies."
		return capability
	}

	capability.LimitSupported = true
	return capability
}

func toolExists(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func isRoot() bool {
	switch runtime.GOOS {
	case "linux":
		cmd := exec.Command("id", "-u")
		out, err := cmd.Output()
		if err != nil {
			return false
		}
		return strings.TrimSpace(string(out)) == "0"
	case "windows":
		return exec.Command("net", "session").Run() == nil
	default:
		return false
	}
}

func commandTimeout() time.Duration {
	return 12 * time.Second
}

func powershellCmdletExists(name string) bool {
	if !toolExists("powershell") {
		return false
	}
	cmd := exec.Command(
		"powershell",
		"-NoProfile",
		"-ExecutionPolicy",
		"Bypass",
		"-Command",
		"if (Get-Command "+name+" -ErrorAction SilentlyContinue) { exit 0 } else { exit 1 }",
	)
	return cmd.Run() == nil
}
