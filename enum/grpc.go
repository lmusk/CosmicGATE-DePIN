package enum

type GRPCEndpoint string

const (
	GRPCPortSecurePort   GRPCEndpoint = "8888"
	GRPCPortInsecurePort GRPCEndpoint = "8889"
)

func (x GRPCEndpoint) String() string {
	return string(x)
}
