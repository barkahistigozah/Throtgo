package network

type Interface struct {
	Name         string `json:"name"`
	HardwareAddr string `json:"hardwareAddr"`
	IPv4         string `json:"ipv4"`
	CIDR         string `json:"cidr"`
	Gateway      string `json:"gateway,omitempty"`
	IsDefault    bool   `json:"isDefault"`
	IsWireless   bool   `json:"isWireless"`
}

type Device struct {
	IP         string `json:"ip"`
	MAC        string `json:"mac,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
	Vendor     string `json:"vendor"`
	DeviceType string `json:"deviceType"`
	OSHint     string `json:"osHint,omitempty"`
	IsGateway  bool   `json:"isGateway"`
	IsLocal    bool   `json:"isLocal"`
	OpenPorts  []int  `json:"openPorts,omitempty"`
}

type ScanResult struct {
	Interface       Interface `json:"interface"`
	Devices         []Device  `json:"devices"`
	ScannedHosts    int       `json:"scannedHosts"`
	RangeWasLimited bool      `json:"rangeWasLimited"`
}
