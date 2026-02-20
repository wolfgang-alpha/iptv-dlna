package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"

	"tv/dlna"
	"tv/m3u"
	"tv/ssdp"
	"tv/stream"
	"tv/upnp"
)

var eventCounter atomic.Int64

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8200"
	}

	m3uPath := os.Getenv("M3U_PATH")
	if m3uPath == "" {
		m3uPath = "/data/channels.m3u"
	}

	channels, err := m3u.Parse(m3uPath)
	if err != nil {
		log.Fatalf("Failed to parse M3U: %v", err)
	}
	log.Printf("Loaded %d channels from %s", len(channels), m3uPath)

	// Find local IP for SSDP location
	ip := getLocalIP()
	base := fmt.Sprintf("http://%s:%s", ip, port)
	log.Printf("Base URL: %s", base)

	// Configure services
	upnp.SetChannels(channels)
	upnp.SetBaseURL(base)
	stream.SetChannels(channels)

	// Start SSDP
	ssdpServer := ssdp.NewServer(base + "/device.xml")
	if err := ssdpServer.Start(); err != nil {
		log.Fatalf("SSDP start: %v", err)
	}
	log.Println("SSDP discovery active")

	// HTTP routes
	mux := http.NewServeMux()
	mux.HandleFunc("/device.xml", upnp.DeviceHandler)
	mux.HandleFunc("/ContentDirectory/control", upnp.ContentDirectoryHandler)
	mux.HandleFunc("/ContentDirectory/scpd.xml", upnp.ContentDirectorySCPD)
	mux.HandleFunc("/ContentDirectory/event", eventHandler)
	mux.HandleFunc("/ConnectionManager/control", upnp.ConnectionManagerHandler)
	mux.HandleFunc("/ConnectionManager/scpd.xml", upnp.ConnectionManagerSCPD)
	mux.HandleFunc("/ConnectionManager/event", eventHandler)
	mux.HandleFunc("/stream/", stream.Handler)

	server := &http.Server{
		Addr:    ":" + port,
		Handler: logMiddleware(mux),
	}

	// Graceful shutdown
	done := make(chan os.Signal, 1)
	signal.Notify(done, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("Listening on :%s", port)
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("HTTP server: %v", err)
		}
	}()

	<-done
	log.Println("Shutting down...")
	ssdpServer.Stop()
	server.Close()
}

func logMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		soap := r.Header.Get("SOAPAction")
		if soap != "" {
			log.Printf("HTTP %s %s [SOAPAction: %s] from %s", r.Method, r.URL.Path, soap, r.RemoteAddr)
		} else {
			log.Printf("HTTP %s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
		}
		// Log key headers for debugging
		if r.Method == "SUBSCRIBE" || r.Method == "UNSUBSCRIBE" {
			log.Printf("  Callback: %s  NT: %s  Timeout: %s  SID: %s",
				r.Header.Get("Callback"), r.Header.Get("NT"),
				r.Header.Get("Timeout"), r.Header.Get("SID"))
		}
		next.ServeHTTP(w, r)
	})
}

// eventHandler handles UPnP event SUBSCRIBE/UNSUBSCRIBE/RENEW
func eventHandler(w http.ResponseWriter, r *http.Request) {
	sid := r.Header.Get("SID")

	switch {
	case r.Method == "SUBSCRIBE" && sid != "":
		// Renewal
		log.Printf("Event renewal: SID=%s", sid)
		w.Header().Set("SID", sid)
		w.Header().Set("Server", fmt.Sprintf("Linux/1.0 UPnP/1.0 %s/1.0", dlna.ServerName))
		w.Header().Set("Timeout", "Second-1800")
		w.WriteHeader(http.StatusOK)

	case r.Method == "SUBSCRIBE":
		// New subscription
		n := eventCounter.Add(1)
		newSID := fmt.Sprintf("uuid:event-%d", n)
		callback := r.Header.Get("Callback")
		log.Printf("Event subscribe: SID=%s callback=%s path=%s", newSID, callback, r.URL.Path)

		w.Header().Set("SID", newSID)
		w.Header().Set("Server", fmt.Sprintf("Linux/1.0 UPnP/1.0 %s/1.0", dlna.ServerName))
		w.Header().Set("Timeout", "Second-1800")
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusOK)

		// Send initial event notification to callback if provided
		if callback != "" {
			go sendInitialEvent(callback, newSID, r.URL.Path)
		}

	case r.Method == "UNSUBSCRIBE":
		log.Printf("Event unsubscribe: SID=%s", sid)
		w.WriteHeader(http.StatusOK)

	default:
		w.WriteHeader(http.StatusOK)
	}
}

func sendInitialEvent(callback, sid, path string) {
	// Extract URL from <url> format
	cb := strings.Trim(callback, "<>")

	var body string
	if strings.Contains(path, "ContentDirectory") {
		body = `<?xml version="1.0" encoding="utf-8"?>
<e:propertyset xmlns:e="urn:schemas-upnp-org:event-1-0">
  <e:property>
    <SystemUpdateID>1</SystemUpdateID>
  </e:property>
</e:propertyset>`
	} else {
		body = `<?xml version="1.0" encoding="utf-8"?>
<e:propertyset xmlns:e="urn:schemas-upnp-org:event-1-0">
  <e:property>
    <SourceProtocolInfo>http-get:*:video/mpeg:*</SourceProtocolInfo>
  </e:property>
  <e:property>
    <SinkProtocolInfo></SinkProtocolInfo>
  </e:property>
</e:propertyset>`
	}

	req, err := http.NewRequest("NOTIFY", cb, strings.NewReader(body))
	if err != nil {
		log.Printf("Event notify create error: %v", err)
		return
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("NT", "upnp:event")
	req.Header.Set("NTS", "upnp:propchange")
	req.Header.Set("SID", sid)
	req.Header.Set("SEQ", "0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("Event notify send error: %v", err)
		return
	}
	resp.Body.Close()
	log.Printf("Event notify sent to %s: %d", cb, resp.StatusCode)
}

func getLocalIP() string {
	if ip := os.Getenv("HOST_IP"); ip != "" {
		return ip
	}

	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}

	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() && ipNet.IP.To4() != nil {
			return ipNet.IP.String()
		}
	}

	return "127.0.0.1"
}
