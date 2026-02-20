package upnp

import (
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"tv/dlna"
	"tv/m3u"
)

var channels []m3u.Channel
var baseURL string

func SetChannels(ch []m3u.Channel) {
	channels = ch
}

func SetBaseURL(url string) {
	baseURL = url
}

// SOAP envelope for parsing Browse requests
type browseEnvelope struct {
	XMLName xml.Name   `xml:"Envelope"`
	Body    browseBody `xml:"Body"`
}

type browseBody struct {
	Browse browseAction `xml:"Browse"`
}

type browseAction struct {
	ObjectID       string `xml:"ObjectID"`
	BrowseFlag     string `xml:"BrowseFlag"`
	StartingIndex  int    `xml:"StartingIndex"`
	RequestedCount int    `xml:"RequestedCount"`
}

func ContentDirectoryHandler(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}

	soapAction := r.Header.Get("SOAPAction")
	log.Printf("SOAP action: %s", soapAction)
	log.Printf("SOAP body: %s", string(body))

	if strings.Contains(soapAction, "Browse") {
		handleBrowse(w, body)
	} else if strings.Contains(soapAction, "GetSystemUpdateID") {
		handleSystemUpdateID(w)
	} else if strings.Contains(soapAction, "GetSearchCapabilities") {
		handleSearchCapabilities(w)
	} else if strings.Contains(soapAction, "GetSortCapabilities") {
		handleSortCapabilities(w)
	} else if strings.Contains(soapAction, "X_GetFeatureList") {
		handleGetFeatureList(w)
	} else {
		log.Printf("Unknown SOAP action: %s", soapAction)
		w.Header().Set("Content-Type", "text/xml; charset=utf-8")
		w.Header().Set("Ext", "")
		w.WriteHeader(http.StatusOK)
	}
}

func handleBrowse(w http.ResponseWriter, body []byte) {
	var env browseEnvelope
	if err := xml.Unmarshal(body, &env); err != nil {
		log.Printf("Browse XML parse error: %v", err)
	}

	browse := env.Body.Browse
	log.Printf("Browse: ObjectID=%q Flag=%q Start=%d Count=%d",
		browse.ObjectID, browse.BrowseFlag, browse.StartingIndex, browse.RequestedCount)

	var didl string
	var numReturned, totalMatches int

	if browse.ObjectID == "0" && browse.BrowseFlag == "BrowseDirectChildren" {
		didl, numReturned, totalMatches = buildChannelList(browse.StartingIndex, browse.RequestedCount)
	} else if browse.ObjectID == "0" {
		// BrowseMetadata for root — also handle empty BrowseFlag as metadata
		didl = `<DIDL-Lite xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/" xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dlna="urn:schemas-dlna-org:metadata-1-0/" xmlns:sec="http://www.sec.co.kr/dlna">` +
			`<container id="0" parentID="-1" restricted="1" searchable="1" childCount="` + fmt.Sprint(len(channels)) + `">` +
			`<dc:title>TV Channels</dc:title>` +
			`<upnp:class>object.container.storageFolder</upnp:class>` +
			`<upnp:storageUsed>-1</upnp:storageUsed>` +
			`</container>` +
			`</DIDL-Lite>`
		numReturned = 1
		totalMatches = 1
	} else {
		didl, numReturned, totalMatches = buildItemMetadata(browse.ObjectID)
	}

	escapedDIDL := dlnaEscape(didl)

	resp := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body>
<u:BrowseResponse xmlns:u="urn:schemas-upnp-org:service:ContentDirectory:1">
<Result>%s</Result>
<NumberReturned>%d</NumberReturned>
<TotalMatches>%d</TotalMatches>
<UpdateID>1</UpdateID>
</u:BrowseResponse>
</s:Body>
</s:Envelope>`, escapedDIDL, numReturned, totalMatches)

	log.Printf("Browse response length: %d bytes", len(resp))
	log.Printf("Browse DIDL (unescaped): %s", didl)

	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Ext", "")
	w.Write([]byte(resp))
}

func buildChannelList(start, count int) (string, int, int) {
	total := len(channels)
	if count == 0 || count > total {
		count = total
	}

	end := start + count
	if end > total {
		end = total
	}

	var b strings.Builder
	b.WriteString(`<DIDL-Lite xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/" xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dlna="urn:schemas-dlna-org:metadata-1-0/" xmlns:sec="http://www.sec.co.kr/dlna">`)

	for _, ch := range channels[start:end] {
		streamURL := fmt.Sprintf("%s/stream/%d", baseURL, ch.ID)
		b.WriteString(fmt.Sprintf(
			`<item id="%d" parentID="0" restricted="1">`+
				`<dc:title>%s</dc:title>`+
				`<upnp:class>object.item.videoItem.videoBroadcast</upnp:class>`+
				`<res protocolInfo="http-get:*:video/mpeg:%s">%s</res>`+
				`</item>`,
			ch.ID, xmlEscapeValue(ch.Name), dlna.DLNAFlags, xmlEscapeValue(streamURL)))
	}

	b.WriteString(`</DIDL-Lite>`)
	returned := end - start
	return b.String(), returned, total
}

func buildItemMetadata(objectID string) (string, int, int) {
	for _, ch := range channels {
		if fmt.Sprint(ch.ID) == objectID {
			streamURL := fmt.Sprintf("%s/stream/%d", baseURL, ch.ID)
			didl := `<DIDL-Lite xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:upnp="urn:schemas-upnp-org:metadata-1-0/upnp/" xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/" xmlns:dlna="urn:schemas-dlna-org:metadata-1-0/" xmlns:sec="http://www.sec.co.kr/dlna">` +
				fmt.Sprintf(
					`<item id="%d" parentID="0" restricted="1">`+
						`<dc:title>%s</dc:title>`+
						`<upnp:class>object.item.videoItem.videoBroadcast</upnp:class>`+
						`<res protocolInfo="http-get:*:video/mpeg:%s">%s</res>`+
						`</item>`,
					ch.ID, xmlEscapeValue(ch.Name), dlna.DLNAFlags, xmlEscapeValue(streamURL)) +
				`</DIDL-Lite>`
			return didl, 1, 1
		}
	}
	return `<DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/"></DIDL-Lite>`, 0, 0
}

func handleSystemUpdateID(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Ext", "")

	fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body>
<u:GetSystemUpdateIDResponse xmlns:u="urn:schemas-upnp-org:service:ContentDirectory:1">
<Id>1</Id>
</u:GetSystemUpdateIDResponse>
</s:Body>
</s:Envelope>`)
}

func handleSearchCapabilities(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Ext", "")

	fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body>
<u:GetSearchCapabilitiesResponse xmlns:u="urn:schemas-upnp-org:service:ContentDirectory:1">
<SearchCaps></SearchCaps>
</u:GetSearchCapabilitiesResponse>
</s:Body>
</s:Envelope>`)
}

func handleSortCapabilities(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Ext", "")

	fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body>
<u:GetSortCapabilitiesResponse xmlns:u="urn:schemas-upnp-org:service:ContentDirectory:1">
<SortCaps></SortCaps>
</u:GetSortCapabilitiesResponse>
</s:Body>
</s:Envelope>`)
}

func handleGetFeatureList(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Ext", "")

	features := dlnaEscape(`<?xml version="1.0" encoding="UTF-8"?>` +
		`<Features xmlns="urn:schemas-upnp-org:av:avs" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="urn:schemas-upnp-org:av:avs http://www.upnp.org/schemas/av/avs.xsd">` +
		`<Feature name="samsung.com_BASICVIEW" version="1">` +
		`<container id="0" type="object.item.videoItem"/>` +
		`</Feature>` +
		`</Features>`)

	fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?>
<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">
<s:Body>
<u:X_GetFeatureListResponse xmlns:u="urn:schemas-upnp-org:service:ContentDirectory:1">
<FeatureList>%s</FeatureList>
</u:X_GetFeatureListResponse>
</s:Body>
</s:Envelope>`, features)
}

func ContentDirectorySCPD(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")

	fmt.Fprint(w, `<?xml version="1.0" encoding="utf-8"?>
<scpd xmlns="urn:schemas-upnp-org:service-1-0">
  <specVersion>
    <major>1</major>
    <minor>0</minor>
  </specVersion>
  <actionList>
    <action>
      <name>Browse</name>
      <argumentList>
        <argument><name>ObjectID</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_ObjectID</relatedStateVariable></argument>
        <argument><name>BrowseFlag</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_BrowseFlag</relatedStateVariable></argument>
        <argument><name>Filter</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_Filter</relatedStateVariable></argument>
        <argument><name>StartingIndex</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_Index</relatedStateVariable></argument>
        <argument><name>RequestedCount</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_Count</relatedStateVariable></argument>
        <argument><name>SortCriteria</name><direction>in</direction><relatedStateVariable>A_ARG_TYPE_SortCriteria</relatedStateVariable></argument>
        <argument><name>Result</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_Result</relatedStateVariable></argument>
        <argument><name>NumberReturned</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_Count</relatedStateVariable></argument>
        <argument><name>TotalMatches</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_Count</relatedStateVariable></argument>
        <argument><name>UpdateID</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_UpdateID</relatedStateVariable></argument>
      </argumentList>
    </action>
    <action>
      <name>GetSystemUpdateID</name>
      <argumentList>
        <argument><name>Id</name><direction>out</direction><relatedStateVariable>SystemUpdateID</relatedStateVariable></argument>
      </argumentList>
    </action>
    <action>
      <name>GetSearchCapabilities</name>
      <argumentList>
        <argument><name>SearchCaps</name><direction>out</direction><relatedStateVariable>SearchCapabilities</relatedStateVariable></argument>
      </argumentList>
    </action>
    <action>
      <name>GetSortCapabilities</name>
      <argumentList>
        <argument><name>SortCaps</name><direction>out</direction><relatedStateVariable>SortCapabilities</relatedStateVariable></argument>
      </argumentList>
    </action>
    <action>
      <name>X_GetFeatureList</name>
      <argumentList>
        <argument><name>FeatureList</name><direction>out</direction><relatedStateVariable>A_ARG_TYPE_Featurelist</relatedStateVariable></argument>
      </argumentList>
    </action>
  </actionList>
  <serviceStateTable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_ObjectID</name><dataType>string</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_Result</name><dataType>string</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_BrowseFlag</name><dataType>string</dataType>
      <allowedValueList><allowedValue>BrowseMetadata</allowedValue><allowedValue>BrowseDirectChildren</allowedValue></allowedValueList>
    </stateVariable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_Filter</name><dataType>string</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_SortCriteria</name><dataType>string</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_Index</name><dataType>ui4</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_Count</name><dataType>ui4</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_UpdateID</name><dataType>ui4</dataType></stateVariable>
    <stateVariable sendEvents="yes"><name>SystemUpdateID</name><dataType>ui4</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>SearchCapabilities</name><dataType>string</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>SortCapabilities</name><dataType>string</dataType></stateVariable>
    <stateVariable sendEvents="no"><name>A_ARG_TYPE_Featurelist</name><dataType>string</dataType></stateVariable>
  </serviceStateTable>
</scpd>`)
}

// dlnaEscape escapes XML for embedding in SOAP Result elements.
// Uses &quot; instead of &#34; for Samsung TV compatibility.
func dlnaEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

func xmlEscapeValue(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}
