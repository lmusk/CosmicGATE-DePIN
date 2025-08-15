package auth

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"math/big"
	"p2pGenerate/db"
	"sync"
	"time"

	"github.com/google/uuid"
	// Generated from enrollment.proto
	pb "p2pGenerate/grpcModels" // Adjust module path as needed
)

// Puzzle parameters
const (
	PuzzleIterations = 1000       // Number of LCG iterations
	lcgA             = 22695477   // LCG multiplier
	lcgC             = 1          // LCG increment
	modMask          = 0xffffffff // 32-bit
)

// EnrollmentServer implements pb.EnrollmentServer
type EnrollmentServer struct {
	pb.UnimplementedEnrollServiceServer

	mu          sync.Mutex
	currentSalt []byte
	currentDate time.Time
	difficulty  uint32 // e.g. 20 => 20 trailing zero bits required
}

// NewEnrollmentServer initializes the server with a random salt & default difficulty
func NewEnrollmentServer() *EnrollmentServer {
	s := &EnrollmentServer{
		difficulty: 20,
	}
	s.updateSalt() // set initial salt
	return s
}

// updateSalt regenerates a salt if the day changed (or if none is set yet).
func (s *EnrollmentServer) updateSalt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	today := dayKey(time.Now())
	if s.currentDate != today || s.currentSalt == nil {
		// Generate 16 random bytes
		salt := make([]byte, 16)
		_, err := rand.Read(salt)
		if err != nil {
			log.Fatalf("Failed to generate salt: %v", err)
		}
		s.currentSalt = salt
		s.currentDate = today
		log.Printf("[Director] New daily salt for %s => %x\n", today.Format("2006-01-02"), salt)
	}
}

func dayKey(t time.Time) time.Time {
	// Normalize to just date (midnight) for daily changes
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// computePuzzleValue is the LCG-based puzzle function for a given salt and nonce
func computePuzzleValue(salt []byte, nonce uint64) uint32 {
	// Convert salt to a big.Int then reduce to 64 bits for XOR
	saltVal := big.NewInt(0).SetBytes(salt).Uint64()
	val := saltVal ^ nonce
	// LCG repeated PuzzleIterations times
	for range PuzzleIterations {
		val = (val*lcgA + lcgC) & modMask
	}

	return uint32(val)
}

// checkPuzzle returns true if the puzzle's trailing bits are zero
func checkPuzzle(salt []byte, nonce uint64, difficulty uint32) bool {
	result := computePuzzleValue(salt, nonce)
	// difficulty=20 => we require 20 trailing zero bits => mask = 1<<20 - 1 = 0xFFFFF
	mask := uint32((1 << difficulty) - 1)

	return (result & mask) == 0
}

// GetSalt returns the current daily salt + puzzle difficulty
func (s *EnrollmentServer) GetSalt(_ context.Context, req *pb.GetSaltRequest) (*pb.GetSaltResponse, error) {
	s.updateSalt()

	s.mu.Lock()
	defer s.mu.Unlock()

	return &pb.GetSaltResponse{
		Salt:       s.currentSalt,
		Difficulty: s.difficulty,
	}, nil
}

// Enroll verifies the PoW, then returns a dummy certificate
func (s *EnrollmentServer) Enroll(_ context.Context, req *pb.EnrollRequest) (*pb.EnrollResponse, error) {
	var alreadyRegisteredNode bool
	err := modelExist(req.ModelName)
	if err != nil {
		log.Printf("[Node] Enroll error: %v Unknown model %s \n", &err, req.ModelName)

		return nil, err
	}
	nodeName := generateRandomNodeName(req.ModelName)
	nName := db.ReadValueEmpty[string]("SELECT b.name FROM users as a, nodes as b, models as m WHERE a.address = $1 AND m.name = $2 AND a.id = b.owner_id AND b.model_id = m.id", req.WalletAddress, req.ModelName)
	if len(nName) != 0 {
		fmt.Println("Node already registered: ", nName)
		nodeName = nName
		alreadyRegisteredNode = true
	}
	fmt.Println("Node name: ", nodeName)

	userID, err := db.ReadValue[int64]("SELECT id FROM users WHERE address = $1", req.WalletAddress)
	if err != nil {
		userID = 0
	}
	s.updateSalt()

	s.mu.Lock()
	salt := s.currentSalt
	diff := s.difficulty
	s.mu.Unlock()

	// Check if client used the current salt
	if !equalBytes(req.Salt, salt) {
		return nil, fmt.Errorf("invalid or outdated salt")
	}
	// Check puzzle
	if !checkPuzzle(salt, req.Nonce, diff) {
		return nil, fmt.Errorf("proof-of-work validation failed (nonce=%d)", req.Nonce)
	}
	log.Printf("[Director] PoW verified! Nonce=%d, difficulty=%d\n", req.Nonce, diff)

	if userID == 0 {
		return nil, fmt.Errorf("user not found")
	}

	if !alreadyRegisteredNode {
		fmt.Println("Inserting new node: ", nodeName)
		_, err = db.InsertSQL("INSERT INTO nodes (name, owner_id, model_id) VALUES ($1, $2, (SELECT id FROM models WHERE name = $3))", nodeName, userID, req.ModelName)
		if err != nil {
			log.Printf("[Node] Enroll error: %v \n", err)
			return nil, err
		}
	}
	dummyCert := []byte(uuid.New().String())
	//return &pb.EnrollResponse{Certificate: dummyCert, NodeName: nodeName}, nil
	return &pb.EnrollResponse{Certificate: dummyCert, NodeName: nodeName, CaCert: dummyCert}, nil
}

func modelExist(name string) error {
	md, err := db.ReadValue[bool]("SELECT EXISTS(SELECT 1 FROM models WHERE name = $1)", name)
	if err != nil {
		log.Println("[Node] Enroll error: ", err)
		return err
	}
	if !md {
		return fmt.Errorf("model not found")
	}
	fmt.Println("Model found: ", name)
	return nil
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func generateRandomNodeName(modelName string) string {
	uid := uuid.New()
	return fmt.Sprintf("node-depin-%s-%s", modelName, uid.String())
}
