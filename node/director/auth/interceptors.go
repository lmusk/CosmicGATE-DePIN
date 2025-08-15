package auth

import (
	"context"
	"fmt"
	"p2pGenerate/utils"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// JWTInterceptor returns a grpc.UnaryServerInterceptor that
// enforces a JWT in the "authorization" metadata.
func JWTInterceptor() grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {

		fmt.Println("AuthInterceptor:", info.FullMethod)

		switch info.FullMethod {
		case "/proto.EnrollService/GetSalt",
			"/proto.EnrollService/Register":
			return handler(ctx, req)
		}

		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, status.Error(codes.Unauthenticated, "missing metadata")
		}
		authHdrs := md["authorization"]
		if len(authHdrs) == 0 {
			return nil, status.Error(codes.Unauthenticated, "authorization token required")
		}

		tokenString := authHdrs[0]
		if !strings.HasPrefix(tokenString, "Bearer ") {
			return nil, status.Error(codes.Unauthenticated, "bad authorization header format")
		}
		tokenString = strings.TrimPrefix(tokenString, "Bearer ")

		_, _, err := utils.ValidateKeyToken(tokenString)
		if err != nil {
			return nil, err
		}

		return handler(ctx, req)
	}
}
