package webAPI

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"github.com/gofiber/fiber/v2"
	"github.com/magiclabs/magic-admin-go"
	"github.com/mr-tron/base58"
	"log"
	"p2pGenerate/db"
	"p2pGenerate/utils"
	"sync"
	"time"
)

type nonceEntry struct {
	Value     string
	ExpiresAt time.Time
}

type nonceStore struct {
	mu   sync.RWMutex
	data map[string]nonceEntry
}

func newNonceStore() *nonceStore {
	return &nonceStore{data: make(map[string]nonceEntry)}
}

func (s *nonceStore) Put(addr, nonce string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[addr] = nonceEntry{Value: nonce, ExpiresAt: time.Now().Add(ttl)}
}

func (s *nonceStore) Get(addr string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ent, ok := s.data[addr]
	if !ok || time.Now().After(ent.ExpiresAt) {
		return "", false
	}

	return ent.Value, true
}

func (s *nonceStore) Delete(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, addr)
}

func randomNonce(bytes int) (string, error) {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return hex.EncodeToString(b), nil
}

func solanaNonceHandler(store *nonceStore, ttl time.Duration) fiber.Handler {
	return func(c *fiber.Ctx) error {
		addr := c.Query("address")
		if addr == "" {
			return c.Status(fiber.StatusBadRequest).
				JSON(fiber.Map{"error": "missing address"})
		}

		nonce, err := randomNonce(16) // 16 bytes = 128-bit
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).
				JSON(fiber.Map{"error": "nonce generation failed"})
		}

		store.Put(addr, nonce, ttl)
		log.Printf("[INFO] nonce issued for %s: %s", addr, nonce)

		return c.JSON(fiber.Map{"nonce": nonce})
	}
}

//nolint:cyclop, its fine.
func verifyHandler(store *nonceStore) fiber.Handler {
	return func(c *fiber.Ctx) error {
		var req struct {
			Address   string `json:"address"`
			Signature string `json:"signature"`
			Message   string `json:"message"`
			Nonce     string `json:"nonce"`
		}
		if err := c.BodyParser(&req); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bad json"})
		}

		expected, ok := store.Get(req.Address)
		if !ok || expected != req.Nonce {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bad or expired nonce"})
		}
		store.Delete(req.Address)

		pubBytes, err := base58.Decode(req.Address)
		if err != nil || len(pubBytes) != ed25519.PublicKeySize {
			return c.Status(fiber.StatusBadRequest).
				JSON(fiber.Map{"error": "invalid address"})
		}

		sigBytes, err := base58.Decode(req.Signature)
		if err != nil || len(sigBytes) != ed25519.SignatureSize {
			return c.Status(fiber.StatusBadRequest).
				JSON(fiber.Map{"error": "invalid signature format"})
		}

		msgBytes := []byte(req.Message)

		if !ed25519.Verify(pubBytes, msgBytes, sigBytes) {
			return c.Status(fiber.StatusUnauthorized).
				JSON(fiber.Map{"error": "signature check failed"})
		}

		if req.Address == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid metadata: email or address is empty"})
		}
		// Check if user already exists
		userID := db.ReadValueEmpty[int64]("SELECT id FROM users WHERE address = $1", req.Address)
		if userID == 0 {
			// Insert new user
			userID, err = db.InsertSQL("INSERT INTO users (address) VALUES ($1) returning id", req.Address)
			if err != nil {
				log.Printf("Failed to insert user: %v", err)

				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to register user"})
			}
		}
		metadata := magic.UserInfo{}

		jwt, err := utils.CreateKeyToken(&metadata, req.Address, userID)
		if err != nil {
			log.Printf("Failed to create JWT: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create JWT token"})
		}

		log.Printf("[INFO] nonce verified for %s: %s", req.Address, req.Nonce)

		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"ok":  true,
			"jwt": jwt,
		})
	}
}
