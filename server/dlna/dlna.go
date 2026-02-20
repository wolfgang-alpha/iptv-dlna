package dlna

import (
	"crypto/sha1"
	"fmt"
)

const (
	ServerName = "TV Channels"

	// DLNA flags for streaming content
	// DLNA.ORG_OP=01 (byte-seek not supported, time-seek not supported)
	// DLNA.ORG_CI=0 (not transcoded — from TV's perspective)
	// DLNA.ORG_FLAGS: streaming-transfer, background-transfer, connection-stalling, DLNA v1.5
	DLNAFlags     = "DLNA.ORG_PN=MPEG_TS_SD_EU;DLNA.ORG_OP=01;DLNA.ORG_CI=0;DLNA.ORG_FLAGS=01700000000000000000000000000000"
	ProtocolInfo  = "http-get:*:video/mpeg:*"
	ContentType   = "video/mpeg"
	TransferMode  = "Streaming"

	DeviceType           = "urn:schemas-upnp-org:device:MediaServer:1"
	ContentDirectoryType = "urn:schemas-upnp-org:service:ContentDirectory:1"
	ConnectionManagerType = "urn:schemas-upnp-org:service:ConnectionManager:1"
)

// StableUDN generates a stable UUID from the server name so the TV
// remembers this server across restarts.
func StableUDN() string {
	h := sha1.New()
	h.Write([]byte(ServerName + "-v2"))
	s := h.Sum(nil)
	return fmt.Sprintf("uuid:%08x-%04x-%04x-%04x-%012x",
		s[0:4], s[4:6], s[6:8], s[8:10], s[10:16])
}
