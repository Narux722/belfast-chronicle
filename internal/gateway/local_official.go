//go:build !core

package gateway

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/ggmolly/belfast/internal/protobuf"
	"github.com/ggmolly/belfast/internal/region"
)

// FetchOfficial asks the region's official gateway for the Android client's
// version now (the state the EN Android client sends, capturedState).
func FetchOfficial(state uint32) (*protobuf.SC_10801, string, error) {
	upstream := Official[region.Current()]
	req := &protobuf.CS_10800{State: proto.Uint32(state), Platform: proto.String(androidPlatform)}
	msg, err := fetchVersion(upstream, req)
	if err != nil {
		return nil, "", fmt.Errorf("upstream %s: %w", upstream, err)
	}
	return msg, fmt.Sprintf("%d/%s", state, androidPlatform), nil
}
