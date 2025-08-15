package webAPI

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/blocto/solana-go-sdk/common"
	"github.com/goccy/go-json"
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/google/uuid"
	"github.com/magiclabs/magic-admin-go"
	"github.com/magiclabs/magic-admin-go/client"
	"log"
	"os"
	"os/signal"
	"p2pGenerate/db"
	"p2pGenerate/model"
	"p2pGenerate/node/director/anchor"
	"p2pGenerate/node/director/grpcServer"
	"p2pGenerate/node/director/sol"
	"p2pGenerate/utils"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	registerNode = anchor.Instruction_RegisterNode.Bytes()
)

var authMap = sync.Map{}
var directSrv *grpcServer.DirectorServer

func StartWebApi(directorSrv *grpcServer.DirectorServer) {
	directSrv = directorSrv
	app := fiber.New(fiber.Config{
		AppName:                      "IMAGE GEN API",
		StrictRouting:                false,
		WriteTimeout:                 time.Second * 35,
		ReadTimeout:                  time.Second * 35,
		IdleTimeout:                  time.Second * 65,
		DisablePreParseMultipartForm: true,
		StreamRequestBody:            true,
	})
	app.Use(cors.New())
	app.Use(logger.New(logger.Config{
		Format:     "[${ip}] ${status} - ${method} ${latency} ${path}",
		TimeFormat: "15:04:05",
		TimeZone:   "Local",
		Done: func(c *fiber.Ctx, logString []byte) {
			if c.Response().StatusCode() != 200 {
				log.Println(string(logString))
			} else {
				log.Println(string(logString))
			}
		},
	}))

	store := newNonceStore()
	ttl := 5 * time.Minute

	//app.Post("/generate", generateHandler)
	app.Get("/status", status)
	app.Post("/wh/anchor", webhookAnchorHandler)
	app.Get("/v1/rewards/claim", utils.Authorized(claimReward))
	app.Get("/v1/rewards/check", utils.Authorized(statusReward))
	app.Get("/v1/solana/nonce", solanaNonceHandler(store, ttl))
	app.Post("/v1/solana/verify", verifyHandler(store))
	//app.Get("/images/:id", imagesHandler)
	app.Get("/ws", websocket.New(WsHandler))
	app.Post("/register", registerHandler)
	app.Post("/collection", utils.Authorized(collectionHandler))
	app.Post("/like", utils.Authorized(likesHandler))

	go func() {
		err := app.Listen(":3000")
		if err != nil {
			panic(err.Error())
		}
	}()
	log.Println("Rest API v1.0.1.7 - COSMICGATE | Running on port 3000")
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM, syscall.SIGINT)

	<-c
	_, cancel := context.WithTimeout(context.Background(), time.Second*15)
	log.Println("/// = = Shutting down = = ///")
	defer cancel()

	os.Exit(0)
}

func statusReward(c *fiber.Ctx) error {
	userID, er := strconv.Atoi(c.Get("User_id"))
	if er != nil {
		fmt.Println("Error converting user_id to int:", er)

		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized, user_id not found"})
	}
	lastReward := db.ReadValueEmpty[sql.NullTime]("SELECT timestamp FROM rewards WHERE user_id = $1 ORDER BY timestamp DESC LIMIT 1", userID)
	if !lastReward.Valid {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true})
	}
	if time.Since(lastReward.Time) < 24*time.Hour {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": false})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true})

}

func claimReward(c *fiber.Ctx) error {
	userID, er := strconv.Atoi(c.Get("User_id"))
	if er != nil {
		fmt.Println("Error converting user_id to int:", er)

		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized, user_id not found"})
	}

	user, err := db.ReadStruct[model.User]("SELECT * FROM users WHERE id = $1", userID)
	if err != nil {
		log.Printf("Failed to get user: %v", err)

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to get user"})
	}

	lastReward := db.ReadValueEmpty[sql.NullTime]("SELECT timestamp FROM rewards WHERE user_id = $1 ORDER BY timestamp DESC LIMIT 1", userID)
	if !lastReward.Valid {
		fmt.Println("Last reward not found in database")
		_, err := db.InsertSQL("INSERT INTO rewards (user_id) VALUES ($1)", userID)
		if err != nil {
			log.Printf("Failed to insert reward: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to claim reward"})
		}
		tx, err := sol.SendTokensWithRentCheck(common.PublicKeyFromString(*user.Address), 10, 6)
		if err != nil {
			log.Printf("Failed to send tokens: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to send tokens"})
		}

		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "message": "Reward claimed successfully", "txid": tx})

	} else {
		log.Printf("Last login time: %v", lastReward.Time)
		if time.Since(lastReward.Time) < 24*time.Hour {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "You can only claim the reward once every 24 hours"})
		}
		// Update last login time
		_, err := db.InsertSQL("INSERT INTO rewards (user_id) VALUES ($1)", userID)
		if err != nil {
			log.Printf("Failed to insert reward: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to claim reward"})
		}
		tx, err := sol.SendTokensWithRentCheck(common.PublicKeyFromString(*user.Address), 10, 6)
		if err != nil {
			log.Printf("Failed to send tokens: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to send tokens"})
		}

		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "message": "Reward claimed successfully", "txid": tx})
	}
}

func likesHandler(c *fiber.Ctx) error {
	userID, er := strconv.Atoi(c.Get("User_id"))
	if er != nil {
		fmt.Println("Error converting user_id to int:", er)

		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized, user_id not found"})
	}
	type Request struct {
		ImageID int64 `json:"image_id"`
	}
	var req Request
	err := c.BodyParser(&req)
	if err != nil {
		log.Printf("Failed to parse request body: %v", err)

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	image, err := db.ReadStruct[model.ImagesDB]("SELECT * FROM images_p2p WHERE id = $1", req.ImageID)
	if err != nil {
		log.Printf("Failed to get image: %v", err)

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to get image"})
	}

	if image.Id == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Image not found"})
	}
	// Check if the user has already liked this image
	likeExists := db.ReadValueEmpty[int64]("SELECT COUNT(*) FROM likes WHERE image_id = $1 AND user_id = $2", image.Id, userID)
	if likeExists > 0 {
		// User has already liked this image, so we remove the like
		_, err = db.InsertSQL("DELETE FROM likes WHERE image_id = $1 AND user_id = $2", image.Id, userID)
		if err != nil {
			log.Printf("Failed to remove like: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to remove like"})
		}

		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "message": "Like removed"})
	} else {
		// User has not liked this image yet, so we add the like
		_, err = db.InsertSQL("INSERT INTO likes (image_id, user_id) VALUES ($1, $2)", image.Id, userID)
		if err != nil {
			log.Printf("Failed to add like: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to add like"})
		}

		return c.Status(fiber.StatusOK).JSON(fiber.Map{"success": true, "message": "Like added"})
	}
}

func collectionHandler(c *fiber.Ctx) error {
	userID, er := strconv.Atoi(c.Get("User_id"))
	if er != nil {
		fmt.Println("Error converting user_id to int:", er)

		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized, user_id not found"})
	}
	type Request struct {
		EventType string `json:"event_name"`
		OrderBy   string `json:"order_by"`
	}

	var req Request
	err := c.BodyParser(&req)
	if err != nil {
		log.Printf("Failed to parse request body: %v", err)

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	query := `
  SELECT
    j.*,
    e.name   AS event_name
  FROM jobs AS j, event_types AS e
  WHERE
    j.user_id = $1 AND
    e.id = j.event_type
    AND j.done = TRUE
`
	args := []any{userID}
	nextPlaceholder := 2

	if req.EventType != "" {
		query += fmt.Sprintf(" AND e.name = $%d", nextPlaceholder)
		args = append(args, req.EventType)
	}

	query += `
  GROUP BY
    j.id,
    e.id
`

	switch strings.ToLower(req.OrderBy) {
	case "new":
		query += " ORDER BY j.time_finish    DESC"
	case "trending":
		// you can order by the alias `like_count`
		query += " ORDER BY j.time_finish    DESC, like_count DESC"
	case "hot":
		query += " ORDER BY like_count       DESC"
	default:
	}

	jobs, err := db.ReadArrayStruct[model.JobsDB](query, args...)
	if err != nil {
		log.Printf("Failed to get jobs: %v", err)

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to get jobs"})
	}

	if len(jobs) == 0 {
		return c.Status(fiber.StatusOK).JSON(fiber.Map{
			"success":    true,
			"collection": []string{},
		})
	}

	wrapperArr := make([]model.WrapperCollection, 0, len(jobs))

	for _, job := range jobs {
		collection, err := db.ReadArrayStruct[model.Locations](`SELECT
  i.id,
  i.location,
  COUNT(l.image_id)                     AS like_count,
  (COUNT(*) FILTER (WHERE l.user_id = $2) > 0) AS user_liked
FROM images_p2p AS i
LEFT JOIN likes AS l
  ON l.image_id = i.id
WHERE i.job_uuid = $1
GROUP BY i.id, i.location;`, job.Uuid, userID)
		if err != nil {
			log.Printf("Failed to get collection: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to get collection"})
		}
		if len(collection) == 0 {
			continue
		}
		ISCollection := false

		if len(collection) > 1 {
			ISCollection = true
		}
		wrap := model.WrapperCollection{
			Uuid:           job.Uuid,
			Prompt:         job.Prompt,
			NegativePrompt: job.NegativePrompt,
			Likes:          job.Likes,
			EventType:      job.EventName,
			IsCollection:   ISCollection,
			Images:         collection,
		}
		wrapperArr = append(wrapperArr, wrap)
	}

	res := model.ResponseCollection{
		Success: true,
		Data:    wrapperArr,
	}

	return c.Status(fiber.StatusOK).JSON(res)
}

func registerHandler(c *fiber.Ctx) error {
	type RegisterReq struct {
		Email    *string `json:"email"`
		DIDToken string  `json:"did_token"`
		Address  string  `json:"address"`
	}
	var req RegisterReq
	err := c.BodyParser(&req)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	cl := magic.NewClientWithRetry(5, time.Second, 10*time.Second)
	m, err := client.New(os.Getenv("MAGIC_SECRET_KEY"), cl)
	if err != nil {
		log.Printf("Failed to create Magic client: %v", err)

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create Magic client"})
	}
	metadata, err := m.User.GetMetadataByToken(req.DIDToken)

	if err != nil {
		log.Printf("Failed to get metadata: %v", err)

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to get user metadata"})
	}

	email := metadata.Email
	address := req.Address

	if email == "" || address == "" {
		log.Printf("Invalid metadata: %v", metadata)

		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid metadata: email or address is empty"})
	}
	// Check if user already exists
	userID := db.ReadValueEmpty[int64]("SELECT id FROM users WHERE email = $1", email)
	if userID == 0 {
		// Insert new user
		userID, err = db.InsertSQL("INSERT INTO users (address, email) VALUES ($1, $2) returning id", address, email)
		if err != nil {
			log.Printf("Failed to insert user: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to register user"})
		}
	} else {
		// Update existing user
		_, err = db.InsertSQL("UPDATE users SET address = $1 WHERE email = $2", address, email)
		if err != nil {
			log.Printf("Failed to update user: %v", err)

			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to update user"})
		}
	}

	jwt, err := utils.CreateKeyToken(metadata, address, userID)
	if err != nil {
		log.Printf("Failed to create JWT: %v", err)

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create JWT token"})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"jwt":     jwt,
	})
}

func status(c *fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok"})
}

type WSRequest struct {
	Action  string          `json:"action"`
	Payload json.RawMessage `json:"payload"`
}

type WSResponse struct {
	Action  string      `json:"action"`
	Success bool        `json:"success"`
	Error   string      `json:"error,omitempty"`
	Payload interface{} `json:"payload,omitempty"`
}

// ----------------------------------------------------------------------------
// WebSocket handler
// ----------------------------------------------------------------------------

func WsHandler(c *websocket.Conn) {
	defer authMap.Delete(c)

	_, msg, err := c.ReadMessage()
	if err != nil {
		writeWS(c, WSResponse{"auth:error", false, "must authenticate first", nil})
		_ = c.Close()

		return
	}
	var wr WSRequest
	if err := json.Unmarshal(msg, &wr); err != nil || wr.Action != "auth" {
		writeWS(c, WSResponse{"auth:error", false, "must authenticate first", nil})
		_ = c.Close()

		return
	}

	var payload struct {
		Token string `json:"token"`
	}
	err = json.Unmarshal(wr.Payload, &payload)
	if err != nil || payload.Token == "" {
		writeWS(c, WSResponse{"auth:error", false, "unauthenticated", nil})
		_ = c.Close()

		return
	}
	uidAny, _, err := utils.ValidateKeyToken(payload.Token)
	if err != nil {
		writeWS(c, WSResponse{"auth:error", false, "invalid token", nil})
		_ = c.Close()

		return
	}

	authMap.Store(c, uidAny)

	for {
		_, msg, err := c.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Println("read error:", err)
			}

			return
		}

		var req WSRequest
		if err := json.Unmarshal(msg, &req); err != nil {
			writeWS(c, WSResponse{Action: "invalid", Success: false, Error: err.Error()})

			continue
		}

		switch req.Action {
		case "status":
			handleStatusWS(c)
		case "generate":
			handleGenerateWS(c, req.Payload)
		case "images":
			handleImagesWS(c, req.Payload)
		default:
			writeWS(c, WSResponse{Action: req.Action + ":error", Success: false, Error: "unknown action"})
		}
	}
}

// ----------------------------------------------------------------------------
// Individual WS action handlers (one‑to‑one ports of former REST handlers)
// ----------------------------------------------------------------------------

func handleStatusWS(c *websocket.Conn) {
	writeWS(c, WSResponse{Action: "status", Success: true, Payload: fiber.Map{"status": "ok"}})
}

func handleGenerateWS(c *websocket.Conn, raw json.RawMessage) {
	if pretty, err := utils.PrettyJson(raw); err == nil {
		log.Println(pretty)
	}
	uidAny, ok := authMap.Load(c)
	if !ok {
		writeWS(c, WSResponse{Action: "generate error", Success: false, Error: "must authenticate first"})
		_ = c.Close()

		return
	}
	userID := uidAny.(int64)

	req := new(model.WAGenerateImageReq)
	if err := json.Unmarshal(raw, req); err != nil {
		writeWS(c, WSResponse{Action: "generate:error", Success: false, Error: err.Error()})

		return
	}

	if pretty, err := utils.PrettyJson(req); err == nil {
		log.Println(pretty)
	}

	// Same validation flow as old HTTP handler
	modelID := db.ReadValueEmpty[int64]("SELECT id FROM models WHERE workflow_json = $1", req.PromptFile)
	if modelID == 0 {
		log.Println("No model found")
		writeWS(c, WSResponse{Action: "generate:error", Success: false, Error: "model not found"})

		return
	}

	eventID := db.ReadValueEmpty[int64]("SELECT id FROM event_types WHERE name = $1", req.EventType)
	if eventID == 0 {
		var err error
		eventID, err = db.InsertSQL("INSERT INTO event_types (name) VALUES ($1) RETURNING id", req.EventType)
		if err != nil {
			log.Println("Error inserting event type: ", err)
			writeWS(c, WSResponse{Action: "generate:error", Success: false, Error: err.Error()})

			return
		}
	}

	// Pick free node
	type node struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
	}
	// robin round selection
	nodes, err := db.ReadArrayStruct[node](
		`WITH job_count AS (
        SELECT COUNT(*) as total_jobs FROM jobs
			),
			available_nodes AS (
				SELECT n.id, n.name, 
					   ROW_NUMBER() OVER (ORDER BY n.id) as row_num,
					   COUNT(*) OVER () as total_count
				FROM nodes AS n
				WHERE n.available AND n.busy = FALSE AND n.model_id = $1
			)
			SELECT id, name
			FROM available_nodes, job_count
			WHERE row_num = (total_jobs % total_count) + 1
			LIMIT 1;`, modelID)
	if err != nil {
		log.Println("Error reading nodes: ", err)
		writeWS(c, WSResponse{Action: "generate:error", Success: false, Error: err.Error()})

		return
	}
	if len(nodes) == 0 {
		log.Println("No free nodes")
		writeWS(c, WSResponse{Action: "generate:error", Success: false, Error: "all nodes busy"})

		return
	}
	nodePicked := nodes[0]

	// Create job ID
	jobID, _ := uuid.NewUUID()

	// Persist job
	if _, err := db.InsertSQL(
		"INSERT INTO jobs (node_id, prompt, prompt_file, num_of_images, uuid, event_type, negative_prompt, user_id, aspect_ratio) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)",
		nodePicked.ID, req.Prompt, req.PromptFile, req.NumberOfImages, jobID.String(), eventID, req.NegativePrompt, userID, req.AspectRatio); err != nil {
		log.Println("Error inserting job: ", err)
		writeWS(c, WSResponse{Action: "generate:error", Success: false, Error: err.Error()})

		return
	}

	// Tell node to start job
	if err := directSrv.PushGenerateCommand(nodePicked.Name, jobID.String(), *req); err != nil {
		log.Println("Error pushing command to node: ", err)
		writeWS(c, WSResponse{Action: "generate:error", Success: false, Error: err.Error()})

		return
	}

	writeWS(c, WSResponse{
		Action:  "generate:done",
		Success: true,
		Payload: fiber.Map{"node_id": nodePicked.Name, "job_id": jobID.String()},
	})
}

// client payload: { "job_id": "..." }
func handleImagesWS(c *websocket.Conn, raw json.RawMessage) {
	var q struct {
		JobID string `json:"job_id"`
	}
	if err := json.Unmarshal(raw, &q); err != nil || q.JobID == "" {
		writeWS(c, WSResponse{Action: "images:error", Success: false, Error: "missing job_id"})

		return
	}

	job, err := db.ReadStruct[model.JobsDB]("SELECT * FROM jobs WHERE uuid = $1", q.JobID)
	if err != nil {
		writeWS(c, WSResponse{Action: "images:error", Success: false, Error: err.Error()})

		return
	}

	if !job.Done {
		writeWS(c, WSResponse{Action: "images:progress", Success: true, Payload: fiber.Map{"done": false}})

		return
	}

	images, err := db.ReadArrayStruct[model.ImagesDB]("SELECT * FROM images_p2p WHERE job_uuid = $1", q.JobID)
	if err != nil {
		writeWS(c, WSResponse{Action: "images:error", Success: false, Error: err.Error()})

		return
	}
	if len(images) == 0 {
		writeWS(c, WSResponse{Action: "images:error", Success: false, Error: "no images found"})

		return
	}

	if len(images) == 1 {
		writeWS(c, WSResponse{
			Action:  "images:done",
			Success: true,
			Payload: model.ImageResponse{URL: images[0].Location},
		})

		return
	}

	// >1 images
	urls := make([]model.URLs, 0, len(images))
	for _, img := range images {
		urls = append(urls, model.URLs{URL: img.Location})
	}
	writeWS(c, WSResponse{
		Action:  "images:done",
		Success: true,
		Payload: model.ImageResponse{URLs: urls},
	})
}

// ----------------------------------------------------------------------------
// Helpers
// ----------------------------------------------------------------------------

func writeWS(c *websocket.Conn, resp WSResponse) {
	b, _ := json.Marshal(resp)
	if err := c.WriteMessage(websocket.TextMessage, b); err != nil {
		// connection likely closed – nothing to do
		log.Println("writeWS error:", err)
	}
}
