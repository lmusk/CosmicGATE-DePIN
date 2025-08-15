package auth

import (
	"context"
	"fmt"
	"log"
	"os"
	"p2pGenerate/db"
	pb "p2pGenerate/grpcModels"
	"p2pGenerate/utils"
	"time"

	"github.com/magiclabs/magic-admin-go"
	"github.com/magiclabs/magic-admin-go/client"
)

func (s *EnrollmentServer) Register(_ context.Context, req *pb.RegisterRequest) (*pb.RegisterResponse, error) {
	magicClient, err := s.createMagicClient()
	if err != nil {
		return s.createErrorResponse(), err
	}

	metadata, err := s.getUserMetadata(magicClient, req.DidToken)
	if err != nil {
		return s.createErrorResponse(), err
	}

	if err := s.validateUserData(metadata, req.Address); err != nil {
		return s.createErrorResponse(), err
	}

	userID, err := s.handleUserRegistration(metadata.Email, req.Address)
	if err != nil {
		return s.createErrorResponse(), err
	}

	jwt, err := s.createJWTToken(metadata, req.Address, userID)
	if err != nil {
		return s.createErrorResponse(), err
	}

	return s.createSuccessResponse(jwt, req.Address), nil
}

func (s *EnrollmentServer) createMagicClient() (*client.API, error) {
	cl := magic.NewClientWithRetry(5, time.Second, 10*time.Second)
	m, err := client.New(os.Getenv("MAGIC_SECRET_KEY"), cl)
	if err != nil {
		log.Printf("Failed to create Magic client: %v", err)

		return nil, err
	}

	return m, nil
}

func (s *EnrollmentServer) getUserMetadata(magicClient *client.API, didToken string) (*magic.UserInfo, error) {
	metadata, err := magicClient.User.GetMetadataByToken(didToken)
	if err != nil {
		log.Printf("Failed to get metadata: %v", err)

		return nil, err
	}

	return metadata, nil
}

func (s *EnrollmentServer) validateUserData(metadata *magic.UserInfo, address string) error {
	if metadata.Email == "" || address == "" {
		log.Printf("Invalid metadata: %v", metadata)

		return fmt.Errorf("invalid email or address")
	}

	return nil
}

type User struct {
	ID    int64  `db:"id"`
	Email string `db:"email"`
}

func (s *EnrollmentServer) handleUserRegistration(email, address string) (int64, error) {
	user := s.findUserByAddress(address)

	if user.ID == 0 {
		return s.createNewUser(address, email)
	}

	if user.Email == "" {
		return user.ID, s.updateUserEmail(email, user.ID)
	}

	return user.ID, nil
}

func (s *EnrollmentServer) findUserByAddress(address string) User {
	return db.ReadStructEmpty[User]("SELECT id, email FROM users WHERE address = $1", address)
}

func (s *EnrollmentServer) createNewUser(address, email string) (int64, error) {
	log.Printf("User not found, inserting new user with address: %s", address)
	userID, err := db.InsertSQL("INSERT INTO users (address, email) VALUES ($1, $2) RETURNING id", address, email)
	if err != nil {
		log.Printf("Failed to insert user: %v", err)

		return 0, err
	}

	return userID, nil
}

func (s *EnrollmentServer) updateUserEmail(email string, userID int64) error {
	_, err := db.InsertSQL("UPDATE users SET email = $1 WHERE id = $2", email, userID)
	if err != nil {
		log.Printf("Failed to update user email: %v", err)

		return err
	}

	return nil
}

func (s *EnrollmentServer) createJWTToken(metadata *magic.UserInfo, address string, userID int64) (string, error) {
	jwt, err := utils.CreateKeyToken(metadata, address, userID)
	if err != nil {
		log.Printf("Failed to create JWT: %v", err)

		return "", err
	}

	return jwt, nil
}

func (s *EnrollmentServer) createErrorResponse() *pb.RegisterResponse {
	fmt.Println("Enrollment failed: invalid or outdated salt or proof-of-work validation failed")

	return &pb.RegisterResponse{Success: false}
}

func (s *EnrollmentServer) createSuccessResponse(jwt, address string) *pb.RegisterResponse {
	fmt.Println("Enrollment successful, JWT created")

	return &pb.RegisterResponse{
		Success:       true,
		Jwt:           jwt,
		PublicAddress: address,
	}
}
