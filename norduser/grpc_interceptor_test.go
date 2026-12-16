package norduser

import (
	"context"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	testnorduser "github.com/NordSecurity/nordvpn-linux/test/mock/norduser/service"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/peer"
)

func TestStartNorduserdMiddleware(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name        string
		ctx         context.Context
		enabledUIDs []uint32
	}{
		{
			name:        "no peer credentials",
			ctx:         context.Background(),
			enabledUIDs: []uint32{},
		},
		{
			name: "peer uid without a passwd entry",
			ctx: peer.NewContext(context.Background(), &peer.Peer{
				AuthInfo: internal.UcredAuth{Pid: 1, Uid: 2000000000, Gid: 2000000000},
			}),
			enabledUIDs: []uint32{},
		},
		{
			name: "root peer",
			ctx: peer.NewContext(context.Background(), &peer.Peer{
				AuthInfo: internal.UcredAuth{Pid: 1, Uid: 0, Gid: 0},
			}),
			enabledUIDs: []uint32{0},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			norduserd := testnorduser.NewMockNorduserCombinedService()
			middleware := NewStartNorduserMiddleware(&norduserd)

			middleware.middleware(test.ctx)

			assert.Equal(t, test.enabledUIDs, norduserd.ActionToUIDs[testnorduser.Enable])
		})
	}
}
