package upnp

import (
	"net/http"
	"text/template"

	"tv/dlna"
)

var deviceTemplate = template.Must(template.New("device").Parse(`<?xml version="1.0" encoding="UTF-8"?>
<root xmlns="urn:schemas-upnp-org:device-1-0"
      xmlns:dlna="urn:schemas-dlna-org:device-1-0"
      xmlns:sec="http://www.sec.co.kr/dlna">
  <specVersion>
    <major>1</major>
    <minor>0</minor>
  </specVersion>
  <device>
    <deviceType>{{.DeviceType}}</deviceType>
    <friendlyName>{{.FriendlyName}}</friendlyName>
    <manufacturer>DIY</manufacturer>
    <modelName>TV Channel Server</modelName>
    <modelNumber>1.0</modelNumber>
    <UDN>{{.UDN}}</UDN>
    <dlna:X_DLNADOC>DMS-1.50</dlna:X_DLNADOC>
    <sec:ProductCap>smi,DCM10,getMediaInfo.sec,getCaptionInfo.sec</sec:ProductCap>
    <serviceList>
      <service>
        <serviceType>{{.ContentDirectoryType}}</serviceType>
        <serviceId>urn:upnp-org:serviceId:ContentDirectory</serviceId>
        <SCPDURL>/ContentDirectory/scpd.xml</SCPDURL>
        <controlURL>/ContentDirectory/control</controlURL>
        <eventSubURL>/ContentDirectory/event</eventSubURL>
      </service>
      <service>
        <serviceType>{{.ConnectionManagerType}}</serviceType>
        <serviceId>urn:upnp-org:serviceId:ConnectionManager</serviceId>
        <SCPDURL>/ConnectionManager/scpd.xml</SCPDURL>
        <controlURL>/ConnectionManager/control</controlURL>
        <eventSubURL>/ConnectionManager/event</eventSubURL>
      </service>
    </serviceList>
  </device>
</root>`))

func DeviceHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")

	data := struct {
		DeviceType           string
		FriendlyName         string
		UDN                  string
		ContentDirectoryType string
		ConnectionManagerType string
	}{
		DeviceType:           dlna.DeviceType,
		FriendlyName:         dlna.ServerName,
		UDN:                  dlna.StableUDN(),
		ContentDirectoryType: dlna.ContentDirectoryType,
		ConnectionManagerType: dlna.ConnectionManagerType,
	}

	deviceTemplate.Execute(w, data)
}
