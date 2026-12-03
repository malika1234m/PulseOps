package monitor

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type Target struct {
	ID, UserID, Revision                   int64
	Name, URL, Method                      string
	Expected, Interval, Timeout, Threshold int
}

type Result struct {
	At              time.Time
	Success         bool
	Status, Latency int
	Error           string
	TLSExpires      *time.Time
}

var (
	errRestrictedAddress = errors.New("destination resolved to a restricted address")
	errRedirectLimit     = errors.New("redirect limit reached")
	errRedirectPolicy    = errors.New("redirect target is not permitted")
)

var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	// Use only currently allocated IPv6 global unicast space.
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range blocked {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func ValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" ||
		(u.Scheme != "http" && u.Scheme != "https") || strings.Contains(u.Hostname(), "%") {
		return fmt.Errorf("enter a public HTTP or HTTPS URL without credentials or fragments")
	}
	port := u.Port()
	if port != "" && !(u.Scheme == "http" && port == "80") && !(u.Scheme == "https" && port == "443") {
		return fmt.Errorf("only HTTP port 80 and HTTPS port 443 are supported")
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !public(ip) {
		return fmt.Errorf("destination must be public")
	}
	return nil
}

func Client() *http.Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			if err != nil {
				return nil, err
			}
			if len(addresses) == 0 {
				return nil, fmt.Errorf("no addresses found")
			}
			for _, ip := range addresses {
				if !public(ip) {
					return nil, errRestrictedAddress
				}
			}
			// Dial only the addresses we validated. The transport preserves the original TLS hostname.
			dialer := &net.Dialer{Timeout: 5 * time.Second}
			for _, ip := range addresses {
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				err = dialErr
			}
			return nil, err
		},
		DisableKeepAlives: true, TLSHandshakeTimeout: 5 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	}
	return &http.Client{Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errRedirectLimit
		}
		if err := ValidateURL(req.URL.String()); err != nil {
			return errRedirectPolicy
		}
		if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
			return errRedirectPolicy
		}
		return nil
	}}
}

func Check(ctx context.Context, client *http.Client, target Target) Result {
	start := time.Now()
	result := Result{At: start.UTC()}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(target.Timeout)*time.Second)
	defer cancel()
	if err := ValidateURL(target.URL); err != nil {
		result.Error = err.Error()
		return result
	}
	req, err := http.NewRequestWithContext(ctx, target.Method, target.URL, nil)
	if err != nil {
		result.Error = "invalid request"
		return result
	}
	req.Header.Set("User-Agent", "PulseOps/1.0")
	// Reuse the transport while keeping each monitor's redirect policy local to its check.
	checkClient := *client
	checkClient.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if next.Response.StatusCode == target.Expected || !retryableMethod(target.Method) {
			return http.ErrUseLastResponse
		}
		if client.CheckRedirect != nil {
			return client.CheckRedirect(next, via)
		}
		return errRedirectPolicy
	}
	res, err := checkClient.Do(req)
	result.Latency = int(time.Since(start).Milliseconds())
	if err != nil {
		result.Error = checkError(err)
		return result
	}
	defer res.Body.Close()
	result.Status = res.StatusCode
	result.Success = res.StatusCode == target.Expected
	if !result.Success {
		result.Error = fmt.Sprintf("expected HTTP %d, received %d", target.Expected, res.StatusCode)
	}
	if res.TLS != nil && len(res.TLS.PeerCertificates) > 0 {
		expiry := res.TLS.PeerCertificates[0].NotAfter.UTC()
		result.TLSExpires = &expiry
	}
	return result
}

func retryableMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

func checkError(err error) string {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	var network net.Error
	switch {
	case errors.Is(err, errRestrictedAddress):
		return errRestrictedAddress.Error()
	case errors.Is(err, errRedirectLimit):
		return errRedirectLimit.Error()
	case errors.Is(err, errRedirectPolicy):
		return errRedirectPolicy.Error()
	case errors.Is(err, context.Canceled):
		return "request canceled"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return "request timed out"
	case errors.As(err, &dns):
		return "DNS resolution failed"
	case errors.As(err, &cert):
		return "TLS certificate verification failed"
	default:
		return "connection failed"
	}
}
