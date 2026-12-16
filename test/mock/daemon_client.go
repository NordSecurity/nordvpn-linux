package mock

import (
	"context"
	"io"

	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"google.golang.org/grpc"
)

type MockDaemonClient struct {
	pb.DaemonClient
	CitiesResponse         []*pb.ServerGroup
	GroupsResponse         []*pb.ServerGroup
	CountriesResponse      []*pb.ServerGroup
	PingFn                 func() (*pb.PingResponse, error)
	LoginWithTokenFn       func(ctx context.Context, in *pb.LoginWithTokenRequest) (*pb.LoginResponse, error)
	SetDefaultsFn          func(ctx context.Context, in *pb.SetDefaultsRequest) (*pb.Payload, error)
	SetAutoConnectResponse *pb.Payload
	ConnectResponse        []*pb.Payload
}

func (c MockDaemonClient) Cities(ctx context.Context, in *pb.CitiesRequest, opts ...grpc.CallOption) (*pb.ServerGroupsList, error) {
	if c.CitiesResponse != nil {
		return &pb.ServerGroupsList{
			Type:    internal.CodeSuccess,
			Servers: c.CitiesResponse,
		}, nil
	} else {
		return &pb.ServerGroupsList{
			Type:    internal.CodeEmptyPayloadError,
			Servers: nil,
		}, nil
	}
}

func (c MockDaemonClient) Countries(ctx context.Context, in *pb.Empty, opts ...grpc.CallOption) (*pb.ServerGroupsList, error) {
	if c.CountriesResponse != nil {
		return &pb.ServerGroupsList{
			Type:    internal.CodeSuccess,
			Servers: c.CountriesResponse,
		}, nil
	} else {
		return &pb.ServerGroupsList{
			Type:    internal.CodeEmptyPayloadError,
			Servers: nil,
		}, nil
	}
}
func (c MockDaemonClient) Groups(ctx context.Context, in *pb.Empty, opts ...grpc.CallOption) (*pb.ServerGroupsList, error) {
	if c.GroupsResponse != nil {
		return &pb.ServerGroupsList{
			Type:    internal.CodeSuccess,
			Servers: c.GroupsResponse,
		}, nil
	} else {
		return &pb.ServerGroupsList{
			Type:    internal.CodeEmptyPayloadError,
			Servers: nil,
		}, nil
	}
}

func (c MockDaemonClient) Ping(ctx context.Context, in *pb.Empty, opts ...grpc.CallOption) (*pb.PingResponse, error) {
	return c.PingFn()
}

func (c MockDaemonClient) LoginWithToken(ctx context.Context, in *pb.LoginWithTokenRequest, opts ...grpc.CallOption) (*pb.LoginResponse, error) {
	if c.LoginWithTokenFn != nil {
		return c.LoginWithTokenFn(ctx, in)
	}
	return &pb.LoginResponse{Type: internal.CodeSuccess}, nil
}

func (c MockDaemonClient) ReportUIEvent(ctx context.Context, in *pb.UIEvent, opts ...grpc.CallOption) (*pb.Payload, error) {
	return &pb.Payload{}, nil
}

func (c MockDaemonClient) SetDefaults(ctx context.Context, in *pb.SetDefaultsRequest, opts ...grpc.CallOption) (*pb.Payload, error) {
	if c.SetDefaultsFn != nil {
		return c.SetDefaultsFn(ctx, in)
	}
	return &pb.Payload{Type: internal.CodeSuccess}, nil
}

func (c MockDaemonClient) SetAutoConnect(ctx context.Context, in *pb.SetAutoconnectRequest, opts ...grpc.CallOption) (*pb.Payload, error) {
	if c.SetAutoConnectResponse != nil {
		return c.SetAutoConnectResponse, nil
	}
	return &pb.Payload{Type: internal.CodeSuccess}, nil
}

func (c MockDaemonClient) Connect(ctx context.Context, in *pb.ConnectRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[pb.Payload], error) {
	return &PayloadStream{Payloads: c.ConnectResponse}, nil
}

// PayloadStream is a fake Connect stream: Recv returns Payloads in order, then io.EOF.
type PayloadStream struct {
	// only Recv is implemented, the other stream methods are never called
	grpc.ServerStreamingClient[pb.Payload]
	Payloads []*pb.Payload
	next     int
}

func (s *PayloadStream) Recv() (*pb.Payload, error) {
	allSent := s.next >= len(s.Payloads)
	if allSent {
		return nil, io.EOF
	}

	payload := s.Payloads[s.next]
	s.next++
	return payload, nil
}
