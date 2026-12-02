package main

import (
	"testing"
)

func TestValidateDNSServer(t *testing.T) {
	valid := []string{
		"", // auto
		"192.168.1.1",
		"192.168.1.1:5353",
		"223.5.5.5",
		"https://doh.pub/dns-query",
		"https://1.1.1.1/dns-query",
		"tls://1.1.1.1",
		"tls://1.1.1.1:853",
		"tls://dns.google",
		"tls://dns.google:8853",
		"tls://[2606:4700:4700::1111]:853", // bracketed IPv6 needs a port
		"2606:4700:4700::1111",             // bare IPv6
	}
	for _, s := range valid {
		if err := validateDNSServer(s); err != nil {
			t.Errorf("validateDNSServer(%q) = %v, want nil", s, err)
		}
	}
	invalid := []string{
		"doh.pub", // hostname without https:// is not a server address
		"192.168.1.999",
		"192.168.1.1:99999",
		"http://doh.pub/dns-query", // DoH must be https
		"tls://",                   // empty host
		"tls://foo bar",            // no spaces in hostnames
		"tls://1.1.1.1:99999",
		"tls://[2606::1]",   // bracketed IPv6 without a port is malformed
		"tls://-dns.google", // invalid hostname
	}
	for _, s := range invalid {
		if err := validateDNSServer(s); err == nil {
			t.Errorf("validateDNSServer(%q) should fail", s)
		}
	}
}

func TestBuildDNSQuery(t *testing.T) {
	q := buildDNSQuery(0x1234, "api.github.com")
	if len(q) != 32 {
		t.Fatalf("query length = %d, want 32", len(q))
	}
	if q[0] != 0x12 || q[1] != 0x34 || q[2] != 0x01 || q[3] != 0x00 || q[5] != 0x01 {
		t.Errorf("bad header: %x", q[:12])
	}
	if string(q[13:16]) != "api" || string(q[17:23]) != "github" || string(q[24:27]) != "com" {
		t.Errorf("bad qname: %q", q[12:28])
	}
	if q[28] != 0 || q[29] != 1 || q[30] != 0 || q[31] != 1 {
		t.Errorf("bad QTYPE/QCLASS: %x", q[28:32])
	}
}

// response with a compressed CNAME answer before the A record must still
// yield the A record; NXDOMAIN and empty answers must fail
func TestParseAAnswer(t *testing.T) {
	q := buildDNSQuery(0x1234, "api.github.com")
	resp := append([]byte{}, q...)
	resp[2], resp[3] = 0x81, 0x80 // QR=1, RD=1, RA=1, rcode=0
	resp[6], resp[7] = 0x00, 0x02 // ancount=2

	// answer 1: CNAME github.com — owner compressed to qname at offset 12,
	// rdlen 12 ("github.com" = 1+6+1+3+1)
	resp = append(resp,
		0xC0, 0x0C, 0x00, 0x05, 0x00, 0x01, 0, 0, 0, 60, 0x00, 0x0C,
		0x06, 'g', 'i', 't', 'h', 'u', 'b', 0x03, 'c', 'o', 'm', 0x00,
	)
	// answer 2: A 20.205.243.168
	resp = append(resp,
		0xC0, 0x0C, 0x00, 0x01, 0x00, 0x01, 0, 0, 0, 60, 0x00, 0x04,
		20, 205, 243, 168,
	)
	ip, err := parseAAnswer(resp)
	if err != nil {
		t.Fatal(err)
	}
	if ip != "20.205.243.168" {
		t.Errorf("parseAAnswer = %s, want 20.205.243.168", ip)
	}

	bad := append([]byte{}, resp...)
	bad[3] = 0x83 // NXDOMAIN
	if _, err := parseAAnswer(bad); err == nil {
		t.Error("NXDOMAIN should fail")
	}
	none := append([]byte{}, resp...)
	none[6], none[7] = 0, 0 // no answers
	if _, err := parseAAnswer(none); err == nil {
		t.Error("empty answer section should fail")
	}
}
