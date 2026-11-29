package option

type VLESSInboundOptions struct {
	ListenOptions
	UpMbps   int         `json:"up_mbps,omitempty"`
	DownMbps int         `json:"down_mbps,omitempty"`
	Users    []VLESSUser `json:"users,omitempty"`
	InboundTLSOptionsContainer
	Multiplex *InboundMultiplexOptions `json:"multiplex,omitempty"`
	Transport *V2RayTransportOptions   `json:"transport,omitempty"`
}

type VLESSUser struct {
	Name string `json:"name,omitempty"`
	UUID string `json:"uuid"`
	Flow string `json:"flow,omitempty"`
}

type VLESSOutboundOptions struct {
	DialerOptions
	ServerOptions
	UpMbps   int         `json:"up_mbps,omitempty"`
	DownMbps int         `json:"down_mbps,omitempty"`
	UUID     string      `json:"uuid"`
	Flow     string      `json:"flow,omitempty"`
	Network  NetworkList `json:"network,omitempty"`
	OutboundTLSOptionsContainer
	Multiplex      *OutboundMultiplexOptions `json:"multiplex,omitempty"`
	Transport      *V2RayTransportOptions    `json:"transport,omitempty"`
	PacketEncoding *string                   `json:"packet_encoding,omitempty"`
}
