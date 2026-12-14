package network

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"sync"
	"time"

	"drazil.de/go64u/config"
)

// FoundDevice is an Ultimate device found by ScanLocalNetwork. Everything but
// IP is empty on firmware without the /v1/info endpoint.
type FoundDevice struct {
	IP       string
	Product  string
	Hostname string
	Firmware string
	UniqueID string
}

const (
	scanConnectTimeout = 500 * time.Millisecond
	scanHTTPTimeout    = 2 * time.Second
	scanParallel       = 128
)

// scanHosts returns the IPv4 addresses to probe: all hosts of the private
// subnets this machine is attached to, without its own addresses. Subnets
// larger than /24 are cut down to the /24 around the own address.
func scanHosts() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	own := map[uint32]bool{}
	subnets := map[uint32]bool{} // /24 or smaller: network address -> seen
	type subnet struct{ first, last uint32 }
	var ranges []subnet

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || !ip4.IsPrivate() {
				continue
			}
			ones, bits := ipNet.Mask.Size()
			if bits != 32 || ones > 30 {
				continue
			}
			if ones < 24 {
				ones = 24
			}
			ip := binary.BigEndian.Uint32(ip4)
			own[ip] = true
			mask := ^uint32(0) << (32 - ones)
			network := ip & mask
			if subnets[network] {
				continue
			}
			subnets[network] = true
			ranges = append(ranges, subnet{network + 1, (network | ^mask) - 1})
		}
	}

	var hosts []string
	seen := map[uint32]bool{}
	for _, r := range ranges {
		for ip := r.first; ip <= r.last; ip++ {
			if own[ip] || seen[ip] {
				continue
			}
			seen[ip] = true
			b := make(net.IP, 4)
			binary.BigEndian.PutUint32(b, ip)
			hosts = append(hosts, b.String())
		}
	}
	return hosts
}

func scanGet(client *http.Client, addr, action string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), scanHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://%s/v1/%s", addr, action), nil)
	if err != nil {
		return nil, false
	}
	if pw := config.GetConfig().Password; pw != "" {
		req.Header.Set("X-Password", pw)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return body, err == nil
}

// ProbeDevice reports whether the host at ip answers like an Ultimate: its
// REST API returns {"version": ..., "errors": [...]} for /v1/version.
func ProbeDevice(ip string) (FoundDevice, bool) {
	found, ok := probeAddr(net.JoinHostPort(ip, "80"))
	found.IP = ip
	return found, ok
}

// probeAddr probes the web server at addr (host:port).
func probeAddr(addr string) (FoundDevice, bool) {
	conn, err := net.DialTimeout("tcp", addr, scanConnectTimeout)
	if err != nil {
		return FoundDevice{}, false
	}
	conn.Close()

	client := &http.Client{
		Timeout: scanHTTPTimeout,
		// A redirect is some other web server, not the Ultimate API.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()

	body, ok := scanGet(client, addr, "version")
	if !ok {
		return FoundDevice{}, false
	}
	var version struct {
		Version *string   `json:"version"`
		Errors  *[]string `json:"errors"`
	}
	if json.Unmarshal(body, &version) != nil || version.Version == nil || version.Errors == nil {
		return FoundDevice{}, false
	}

	var found FoundDevice
	if body, ok := scanGet(client, addr, "info"); ok {
		var info struct {
			Product  string `json:"product"`
			Hostname string `json:"hostname"`
			Firmware string `json:"firmware_version"`
			UniqueID string `json:"unique_id"`
		}
		if json.Unmarshal(body, &info) == nil {
			found.Product = info.Product
			found.Hostname = info.Hostname
			found.Firmware = info.Firmware
			found.UniqueID = info.UniqueID
		}
	}
	return found, true
}

// ScanLocalNetwork probes every host of the local subnets and returns the
// Ultimate devices that answered, sorted by address.
func ScanLocalNetwork() []FoundDevice {
	hosts := scanHosts()
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		found []FoundDevice
		sem   = make(chan struct{}, scanParallel)
	)
	for _, ip := range hosts {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if d, ok := ProbeDevice(ip); ok {
				mu.Lock()
				found = append(found, d)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	sort.Slice(found, func(i, j int) bool {
		a, b := net.ParseIP(found[i].IP).To4(), net.ParseIP(found[j].IP).To4()
		return binary.BigEndian.Uint32(a) < binary.BigEndian.Uint32(b)
	})
	return found
}
