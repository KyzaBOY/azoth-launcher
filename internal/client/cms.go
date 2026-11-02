package client

import (
	"fmt"
	"strings"
)

// Patch #7: the CMS endpoint (the menu's news). The client keeps a table of
// defaults for its "omni.*" settings (FUN_14616ae90, exe 1.400); the default of
// omni.cms.endpoint is the literal
//
//	https://d1hkbwzm1bktgo.cloudfront.net
//
// in .rdata, copied with a FIXED length of 0x25 (37) bytes. The client builds
// every CMS URL as "<endpoint>/<key>" (news stories, marketing tiles, world
// messages) and uses the endpoint as the prefix of relative image paths, so
// swapping this one literal in memory points the whole CMS at our server: no
// hosts file, no admin, and a real certificate (the client talks plain HTTPS).
//
// Because the copy length is fixed, the new endpoint must have exactly
// len(CMSEndpointOrig) bytes (no trailing slash: the client adds it). The
// literal is followed by a NUL already, so nothing else moves.
//
// docs: Azoth docs/protocol/news-cms.md.

const (
	// CMSEndpointRVA is the RVA of the literal in .rdata (file offset + 0x1800).
	CMSEndpointRVA uint64 = 0x84cc6c8
	// CMSEndpointOrig is the original default of omni.cms.endpoint.
	CMSEndpointOrig = "https://d1hkbwzm1bktgo.cloudfront.net"
	// CMSEndpointLen is the fixed size of the literal (without the NUL).
	CMSEndpointLen = len(CMSEndpointOrig)
)

// cmsValue checks an endpoint and returns the bytes that replace the literal.
func cmsValue(endpoint string) ([]byte, error) {
	if len(endpoint) != CMSEndpointLen {
		return nil, fmt.Errorf("CMS endpoint must have exactly %d bytes (got %d: %q)", CMSEndpointLen, len(endpoint), endpoint)
	}
	if !strings.HasPrefix(endpoint, "https://") {
		return nil, fmt.Errorf("CMS endpoint must start with https://")
	}
	if strings.HasSuffix(endpoint, "/") {
		return nil, fmt.Errorf("CMS endpoint must not end with '/' (the client adds it)")
	}
	for i := 0; i < len(endpoint); i++ {
		if c := endpoint[i]; c <= 0x20 || c >= 0x7f {
			return nil, fmt.Errorf("CMS endpoint has a forbidden byte 0x%02X at %d", c, i)
		}
	}
	return []byte(endpoint), nil
}
