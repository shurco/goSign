package testutil

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
)

// UseDNS makes the test resolve names from hosts and not from the network, see Resolver.
func UseDNS(t *testing.T, hosts map[string][]string) {
	t.Helper()

	previous := net.DefaultResolver
	net.DefaultResolver = Resolver(hosts)
	t.Cleanup(func() { net.DefaultResolver = previous })
}

// Resolver answers with the addresses in hosts and asks no DNS server.
// A name that is not there does not exist.
func Resolver(hosts map[string][]string) *net.Resolver {
	return &net.Resolver{
		PreferGo: true, // the resolver of the system does not use Dial
		Dial: func(context.Context, string, string) (net.Conn, error) {
			client, server := net.Pipe()
			go func() {
				defer func() { _ = server.Close() }()
				answerDNS(server, hosts)
			}()
			return client, nil
		},
	}
}

// answerDNS reads one question in the format of DNS over TCP and answers it.
func answerDNS(conn io.ReadWriter, hosts map[string][]string) {
	const headerSize, typeA, typeAAAA = 12, 1, 28

	var size uint16
	if binary.Read(conn, binary.BigEndian, &size) != nil {
		return
	}
	query := make([]byte, size)
	if _, err := io.ReadFull(conn, query); err != nil {
		return
	}

	var labels []string
	end := headerSize
	for query[end] != 0 {
		next := end + 1 + int(query[end])
		labels = append(labels, string(query[end+1:next]))
		end = next
	}
	end += 5 // the empty label, the type and the class
	questionType := binary.BigEndian.Uint16(query[end-4:])

	addresses, found := hosts[strings.Join(labels, ".")]
	var count uint16
	var answers []byte
	for _, address := range addresses {
		addr := netip.MustParseAddr(address)
		recordType := uint16(typeAAAA)
		if addr.Is4() {
			recordType = typeA
		}
		if recordType != questionType {
			continue
		}
		count++
		answers = append(answers, 0xc0, headerSize) // the name of the question
		answers = binary.BigEndian.AppendUint16(answers, recordType)
		answers = append(answers, 0, 1, 0, 0, 0, 0) // internet, no caching
		answers = binary.BigEndian.AppendUint16(answers, uint16(addr.BitLen()/8))
		answers = append(answers, addr.AsSlice()...)
	}

	status := byte(0x80) // recursion available
	if !found {
		status |= 3 // no such name
	}
	reply := append([]byte{query[0], query[1], 0x81, status, 0, 1}, byte(count>>8), byte(count), 0, 0, 0, 0)
	reply = append(append(reply, query[headerSize:end]...), answers...)
	_, _ = conn.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(reply))), reply...))
}
