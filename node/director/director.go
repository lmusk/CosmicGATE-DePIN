package main

import (
	"fmt"
	"log"
	"net"
	"p2pGenerate/db"
	pb "p2pGenerate/grpcModels" // from your proto
	"p2pGenerate/node/director/auth"
	"p2pGenerate/node/director/grpcServer"
	"p2pGenerate/node/director/sol"
	"p2pGenerate/node/director/webAPI"
	"p2pGenerate/utils"
	"time"

	"google.golang.org/grpc"
)

const (
	grpcPortSecure   = "8888"
	grpcPortInsecure = "8889"
)

func main() {
	db.InitPostgres()
	go startEnrollServer()
	err := sol.InitializeSolanaClient()
	if err != nil {
		log.Fatalf("Failed to initialize Solana client: %v", err)
	}
	log.Println("[Director] Enroll server started")
	startDirectorServer()
	log.Println("[Director] Director server started")
}

func startEnrollServer() {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", grpcPortInsecure))
	if err != nil {
		log.Fatalf("Failed to listen on enroll port: %v", err)
	}

	utils.NewJWT()
	enrollServer := grpc.NewServer(grpc.UnaryInterceptor(auth.JWTInterceptor()))
	pb.RegisterEnrollServiceServer(enrollServer, auth.NewEnrollmentServer())
	log.Println("[Enroll] Listening insecurely on :" + grpcPortInsecure)

	go sol.StartSolSub()

	if err := enrollServer.Serve(lis); err != nil {
		log.Fatalf("EnrollServer error: %v", err)
	}
}

func startDirectorServer() {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", grpcPortSecure))
	if err != nil {
		log.Fatalf("Failed to listen on director port: %v", err)
	}

	// Load mTLS certs
	//cert, err := tls.LoadX509KeyPair(".cert/cert.pem", ".cert/key.pem")
	//if err != nil {
	//	log.Fatalf("Failed to load server TLS certs: %v", err)
	//}
	//
	//caCert, err := os.ReadFile(".cert/ca.crt")
	//if err != nil {
	//	log.Fatalf("Failed to read CA cert: %v", err)
	//}
	//
	//certPool := x509.NewCertPool()
	//certPool.AppendCertsFromPEM(caCert)
	//
	//creds := credentials.NewTLS(&tls.Config{
	//	Certificates: []tls.Certificate{cert},
	//	ClientAuth:   tls.RequireAndVerifyClientCert,
	//	ClientCAs:    certPool,
	//})

	secureServer := grpc.NewServer(
		//grpc.Creds(creds),
		grpc.MaxRecvMsgSize(1024*1024*100),
		grpc.MaxSendMsgSize(1024*1024*100),
	)

	directorSrv := grpcServer.NewDirectorServer()
	pb.RegisterDirectorServiceServer(secureServer, directorSrv)

	log.Println("[Director] Listening securely on :" + grpcPortSecure)

	go func() {
		if err := secureServer.Serve(lis); err != nil {
			log.Fatalf("Director server error: %v", err)
		}
	}()

	time.Sleep(2 * time.Second)

	webAPI.StartWebApi(directorSrv)
}
