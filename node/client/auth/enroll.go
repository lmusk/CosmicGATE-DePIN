package auth

import (
	"context"
	"fmt"
	"google.golang.org/grpc/credentials/insecure"
	"log"
	"os"
	"p2pGenerate/node/client/config"
	"time"

	"google.golang.org/grpc"

	pb "p2pGenerate/grpcModels" // Adjust module path
)

const (
	PuzzleIterations = 1000
	lcgA             = 22695477
	lcgC             = 1
	modMask          = 0xffffffff
)

// We'll do the same puzzle function as on the director side
func computePuzzleValue(salt []byte, nonce uint64) uint32 {
	saltVal := bytesToUint64(salt)
	val := saltVal ^ nonce
	for i := 0; i < PuzzleIterations; i++ {
		val = (val*lcgA + lcgC) & modMask
	}
	return uint32(val)
}

func bytesToUint64(b []byte) uint64 {
	var out uint64
	for _, bb := range b {
		out = (out << 8) | uint64(bb)
	}
	return out
}

// solvePuzzle tries sequential nonces until the puzzle's trailing bits are zero
// This could be very slow if difficulty is large.
func solvePuzzle(salt []byte, difficulty uint32) uint64 {
	mask := uint32((1 << difficulty) - 1)
	var nonce uint64
	for {
		val := computePuzzleValue(salt, nonce)
		if (val & mask) == 0 {
			return nonce
		}
		nonce++
	}
}

func Enroll(directorAddr string) error {
	walletAddress := os.Getenv("WALLET")
	if walletAddress == "" {
		log.Fatalf("[Node] WALLET env var is required, check your Docker Compose script\n")
	}

	modelName := os.Getenv("MODEL")
	if modelName == "" {
		log.Fatalf("[Node] MODEL env var is required, check your Docker Compose script\n")
	}
	conn, err := grpc.NewClient(directorAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Printf("[Node] Failed to dial director: %v \n", err)
		return err
	}
	defer conn.Close()

	client := pb.NewEnrollServiceClient(conn)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	saltResp, err := client.GetSalt(ctx, &pb.GetSaltRequest{})
	if err != nil {
		log.Printf("[Node] GetSalt error: %v \n", err)
		return err
	}
	salt := saltResp.Salt
	difficulty := saltResp.Difficulty
	log.Printf("[Node] Received salt=%x, difficulty=%d\n", salt, difficulty)

	start := time.Now()
	nonce := solvePuzzle(salt, difficulty)
	elapsed := time.Since(start)
	log.Printf("[Node] Found nonce=%d after %v\n", nonce, elapsed)

	tlsDir := fmt.Sprintf("/app/data/tls/%s", modelName)
	err = os.MkdirAll(tlsDir, 0700)
	if err != nil {
		log.Fatalf("Failed to create TLS directory: %v", err)
	}

	csr, privKey, err := generateCSR()
	if err != nil {
		log.Fatalf("Failed to generate CSR: %v", err)
	}

	privPath := fmt.Sprintf("%s/private.key", tlsDir)
	err = storePrivateKey(privPath, privKey)
	if err != nil {
		log.Fatalf("Failed to store private key: %v", err)
	}

	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()

	enrollResp, err := client.Enroll(ctx2, &pb.EnrollRequest{
		Salt:          salt,
		Nonce:         nonce,
		Csr:           csr,
		WalletAddress: walletAddress,
		ModelName:     modelName,
	})
	if err != nil {
		log.Fatalf("[Node] Enroll error: %v \n", err)
		return err
	}

	certPath := fmt.Sprintf("%s/cert.pem", tlsDir)
	err = storeCertificate(certPath, enrollResp.Certificate)
	if err != nil {
		log.Fatalf("Failed to store certificate: %v", err)
	}

	caPath := fmt.Sprintf("%s/ca.crt", tlsDir)
	err = storeCertificate(caPath, enrollResp.CaCert)
	if err != nil {
		log.Fatalf("Failed to save CA certificate: %v", err)
	}

	cfg := config.Config{NodeName: enrollResp.NodeName, Wallet: walletAddress}
	if err := config.SaveConfig(cfg); err != nil {
		log.Fatalf("[Node] Failed to save config: %v \n", err)
	}

	log.Printf("[Node] Enrollment success!")
	return nil
}
