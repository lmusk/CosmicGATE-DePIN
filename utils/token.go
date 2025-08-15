package utils

import (
	"fmt"
	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/magiclabs/magic-admin-go"
	"log"
	"os"
	"strings"
	"time"
)

type JWT struct {
	privateKey []byte
	publicKey  []byte
}

var JWTTOKEN JWT

func NewJWT() {
	pubKey, err := os.ReadFile(".cert/id_ed25519.pub")
	if err != nil {
		fmt.Println("Error reading public key")
		log.Fatalln(err)
	}
	prvKey, err := os.ReadFile(".cert/id_ed25519")
	if err != nil {
		fmt.Println("Error reading private key")
		log.Fatalln(err)
	}
	JWTTOKEN = JWT{
		privateKey: prvKey,
		publicKey:  pubKey,
	}
}

func CreateKeyToken(userid *magic.UserInfo, wallet string, userID int64) (string, error) {
	key, err := jwt.ParseEdPrivateKeyFromPEM(JWTTOKEN.privateKey)
	if err != nil {
		return "", fmt.Errorf("create: parse key: %w", err)
	}

	email := userid.Email

	if email == "" {
		email = wallet
	}

	claims := make(jwt.MapClaims)
	claims["email"] = email
	claims["idUser"] = userID
	claims["exp"] = time.Now().Add(time.Hour * 24 * 365 * 10).Unix()

	token, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(key)
	if err != nil {
		return "", fmt.Errorf("create: sign token: %w", err)
	}

	return token, nil
}

func ValidateKeyToken(token string) (int64, string, error) {
	key, err := jwt.ParseEdPublicKeyFromPEM(JWTTOKEN.publicKey)
	if err != nil {
		fmt.Println("Error reading public key")
		return 0, "", fmt.Errorf("validate: parse key: %w", err)
	}

	tok, err := jwt.Parse(token, func(jwtToken *jwt.Token) (interface{}, error) {
		if _, ok := jwtToken.Method.(*jwt.SigningMethodEd25519); !ok {
			fmt.Printf("Unexpected signing method")
			return nil, fmt.Errorf("unexpected method: %s", jwtToken.Header["alg"])
		}

		return key, nil
	})
	if err != nil {
		fmt.Println("Error parsing token")
		return 0, "", fmt.Errorf("validate: %w", err)
	}

	claims, ok := tok.Claims.(jwt.MapClaims)
	if !ok || !tok.Valid {
		fmt.Println("Invalid token claims")
		return 0, "", fmt.Errorf("validate: invalid")
	}

	pr, _ := PrettyJson(claims)
	fmt.Println(pr)

	expirationTime, err := claims.GetExpirationTime()
	if err != nil {
		fmt.Println("Error getting expiration time")
		return 0, "", err
	}

	if time.Now().After(expirationTime.Time) {
		fmt.Println("Token has expired")
		return 0, "", fmt.Errorf("validate: token has expired")
	}

	idUser, ok := claims["idUser"].(float64)
	if !ok {
		fmt.Println("idUser claim is not a float64")
		return 0, "", fmt.Errorf("validate: idUser claim is not a float64")
	}

	return int64(idUser), claims["email"].(string), nil
}

func Authorized(handler func(*fiber.Ctx) error) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if len(c.Get("Authorization")) == 0 {
			err := "no token provided"
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": err,
			})

		}

		tokenSplit := strings.Fields(c.Get("Authorization"))
		if len(tokenSplit) != 2 {
			err := "no token provided"
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": err,
			})
		}

		if tokenSplit[0] == "Bearer" {
			id, email, err := ValidateKeyToken(tokenSplit[1])

			if err != nil {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
					"error": "invalid token",
				})
			} else {
				c.Request().Header.Set("user_id", fmt.Sprintf("%d", id))
				c.Request().Header.Set("email", fmt.Sprintf("%s", email))
				return handler(c)
			}
		} else {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid token",
			})
		}
	}
}
