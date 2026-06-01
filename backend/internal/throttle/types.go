package throttle

import "time"

type Dependency struct {
	Name        string `json:"name"`
	Found       bool   `json:"found"`
	InstallHint string `json:"installHint,omitempty"`
}

type Capabilities struct {
	OS              string       `json:"os"`
	Mode            string       `json:"mode"`
	LimitSupported  bool         `json:"limitSupported"`
	IsRoot          bool         `json:"isRoot"`
	NeedsRoot       bool         `json:"needsRoot"`
	Dependencies    []Dependency `json:"dependencies"`
	Reason          string       `json:"reason,omitempty"`
	Warning         string       `json:"warning,omitempty"`
	RecommendedHost string       `json:"recommendedHost,omitempty"`
}

type StartRequest struct {
	Interface string  `json:"interfaceName"`
	GatewayIP string  `json:"gatewayIp"`
	TargetIP  string  `json:"targetIp"`
	TargetMAC string  `json:"targetMac"`
	LimitMbps float64 `json:"limitMbps"`
}

type Session struct {
	ID          string     `json:"id"`
	State       string     `json:"state"`
	Interface   string     `json:"interfaceName"`
	GatewayIP   string     `json:"gatewayIp"`
	TargetIP    string     `json:"targetIp"`
	TargetMAC   string     `json:"targetMac,omitempty"`
	LimitMbps   float64    `json:"limitMbps"`
	StartedAt   time.Time  `json:"startedAt"`
	StoppedAt   *time.Time `json:"stoppedAt,omitempty"`
	CurrentMbps float64    `json:"currentMbps"`
	TotalBytes  uint64     `json:"totalBytes"`
	Packets     uint64     `json:"packets"`
	Overlimits  uint64     `json:"overlimits"`
	LastError   string     `json:"lastError,omitempty"`
	Message     string     `json:"message,omitempty"`
}
