package ssdp

import (
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"tv/dlna"
)

const (
	multicastAddr = "239.255.255.250:1900"
	maxAge        = 1800
)

type Server struct {
	Location string // e.g. http://192.168.1.x:8200/device.xml
	USN      string
	stop     chan struct{}
}

func NewServer(location string) *Server {
	return &Server{
		Location: location,
		USN:      dlna.StableUDN(),
		stop:     make(chan struct{}),
	}
}

func (s *Server) Start() error {
	addr, err := net.ResolveUDPAddr("udp4", multicastAddr)
	if err != nil {
		return err
	}

	conn, err := net.ListenMulticastUDP("udp4", nil, addr)
	if err != nil {
		return fmt.Errorf("listen multicast: %w", err)
	}
	conn.SetReadBuffer(65536)

	// Send initial alive notifications
	go s.advertise()

	// Listen for M-SEARCH
	go s.listen(conn)

	return nil
}

func (s *Server) Stop() {
	close(s.stop)
}

func (s *Server) listen(conn *net.UDPConn) {
	defer conn.Close()
	buf := make([]byte, 4096)

	for {
		select {
		case <-s.stop:
			return
		default:
		}

		conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		n, raddr, err := conn.ReadFromUDP(buf)
		if err != nil {
			continue
		}

		msg := string(buf[:n])
		if !strings.Contains(msg, "M-SEARCH") {
			continue
		}

		// Respond to M-SEARCH for root device, MediaServer, or ssdp:all
		if strings.Contains(msg, "ssdp:all") ||
			strings.Contains(msg, "upnp:rootdevice") ||
			strings.Contains(msg, dlna.DeviceType) ||
			strings.Contains(msg, dlna.ContentDirectoryType) {
			s.respond(raddr)
		}
	}
}

func (s *Server) respond(raddr *net.UDPAddr) {
	resp := fmt.Sprintf("HTTP/1.1 200 OK\r\n"+
		"CACHE-CONTROL: max-age=%d\r\n"+
		"EXT:\r\n"+
		"LOCATION: %s\r\n"+
		"SERVER: Linux/1.0 UPnP/1.0 %s/1.0\r\n"+
		"ST: %s\r\n"+
		"USN: %s::%s\r\n"+
		"CONTENT-LENGTH: 0\r\n"+
		"\r\n",
		maxAge, s.Location, dlna.ServerName, dlna.DeviceType,
		s.USN, dlna.DeviceType)

	conn, err := net.DialUDP("udp4", nil, raddr)
	if err != nil {
		log.Printf("ssdp respond: %v", err)
		return
	}
	defer conn.Close()
	conn.Write([]byte(resp))
}

func (s *Server) advertise() {
	addr, err := net.ResolveUDPAddr("udp4", multicastAddr)
	if err != nil {
		log.Printf("ssdp advertise resolve: %v", err)
		return
	}

	targets := []string{
		"upnp:rootdevice",
		s.USN,
		dlna.DeviceType,
		dlna.ContentDirectoryType,
		dlna.ConnectionManagerType,
	}

	sendAll := func() {
		conn, err := net.DialUDP("udp4", nil, addr)
		if err != nil {
			log.Printf("ssdp advertise dial: %v", err)
			return
		}
		defer conn.Close()

		for _, nt := range targets {
			usn := s.USN
			if nt != s.USN {
				usn = s.USN + "::" + nt
			}

			msg := fmt.Sprintf("NOTIFY * HTTP/1.1\r\n"+
				"HOST: %s\r\n"+
				"CACHE-CONTROL: max-age=%d\r\n"+
				"LOCATION: %s\r\n"+
				"NT: %s\r\n"+
				"NTS: ssdp:alive\r\n"+
				"SERVER: Linux/1.0 UPnP/1.0 %s/1.0\r\n"+
				"USN: %s\r\n"+
				"\r\n",
				multicastAddr, maxAge, s.Location, nt,
				dlna.ServerName, usn)

			conn.Write([]byte(msg))
			time.Sleep(100 * time.Millisecond)
		}
	}

	// Initial burst: send 3 times
	for i := 0; i < 3; i++ {
		sendAll()
		time.Sleep(200 * time.Millisecond)
	}

	// Then periodically
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			sendAll()
		}
	}
}
