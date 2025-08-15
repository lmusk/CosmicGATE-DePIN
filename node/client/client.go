package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"github.com/goccy/go-json"
	"github.com/joho/godotenv"
	"google.golang.org/grpc/credentials"
	"io"
	"log"
	"net/http"
	"os"
	"p2pGenerate/enum"
	"p2pGenerate/model"
	"p2pGenerate/node/client/auth"
	"p2pGenerate/node/client/comfyui"
	"p2pGenerate/node/client/config"
	"p2pGenerate/utils"
	"path/filepath"
	"sync"
	"time"

	"google.golang.org/grpc"
	pb "p2pGenerate/grpcModels"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	enrollHost := fmt.Sprintf("%s:%s", os.Getenv("HOST"), enum.GRPCPortInsecurePort.String())
	if config.IsConfigEmpty() {
		err := auth.Enroll(enrollHost)
		if err != nil {
			log.Fatalf("Failed to enroll: %v", err)
		}
	}

	conf, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	runNodeStream(conf.NodeName)
}

type NodeClient struct {
	mu         sync.Mutex
	stream     pb.DirectorService_NodeStreamClient
	conn       *grpc.ClientConn
	nodeID     string
	mapHistory map[string]string
}

func (c *NodeClient) connect() error {
	var err error
	mdl := os.Getenv("MODEL")
	if mdl == "" {
		return fmt.Errorf("MODEL env var not set")
	}

	tlsDir := fmt.Sprintf("/app/data/tls/%s", mdl)
	certPath := filepath.Join(tlsDir, "cert.pem")
	keyPath := filepath.Join(tlsDir, "private.key")
	caPath := filepath.Join(tlsDir, "ca.crt")

	// Load client certificate and key
	certificate, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return fmt.Errorf("failed to load keypair: %w", err)
	}

	// Load CA cert
	caCert, err := os.ReadFile(caPath)
	if err != nil {
		return fmt.Errorf("failed to read CA certificate: %w", err)
	}
	certPool := x509.NewCertPool()
	if ok := certPool.AppendCertsFromPEM(caCert); !ok {
		return fmt.Errorf("failed to append CA cert")
	}

	// Create TLS config
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{certificate},
		RootCAs:      certPool,
	}

	// Setup gRPC connection with mTLS
	secureHost := fmt.Sprintf("%s:%s", os.Getenv("HOST"), enum.GRPCPortSecurePort.String())
	c.conn, err = grpc.NewClient(
		secureHost,
		grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(1024*1024*100),
			grpc.MaxCallSendMsgSize(1024*1024*100),
		),
	)
	if err != nil {
		return fmt.Errorf("dial error: %w", err)
	}

	client := pb.NewDirectorServiceClient(c.conn)

	c.stream, err = client.NodeStream(context.Background())
	if err != nil {
		c.conn.Close()
		return fmt.Errorf("NodeStream error: %w", err)
	}

	log.Println("[Node] Connected to Director. Stream established.")
	return nil
}

func (c *NodeClient) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
	c.stream = nil
}

func (c *NodeClient) send(msg *pb.NodeMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stream == nil {
		return fmt.Errorf("stream not available")
	}
	return c.stream.Send(msg)
}

// runNodeStream tries to dial the Director and open a bidirectional stream.
// We'll block until the stream fails. Then we return an error and the caller tries to reconnect.
func runNodeStream(nodeID string) {
	client := &NodeClient{nodeID: nodeID}

	for {
		err := client.connect()
		if err != nil {
			log.Printf("Connection failed: %v. Retrying in 5s...", err)
			time.Sleep(5 * time.Second)
			continue
		}

		ctx, cancel := context.WithCancel(context.Background())

		doneChan := make(chan error)

		go func() {
			doneChan <- handleDirectorMessages(client)
		}()

		go checkHistoryPeriodically(ctx, client, 5*time.Second)

		ticker := time.NewTicker(10 * time.Second)

		if err := client.send(&pb.NodeMessage{
			NodeId: nodeID,
			Status: enum.Idle.Int(),
		}); err != nil {
			log.Printf("Initial send error: %v. Reconnecting...", err)
			cancel()
			client.close()
			ticker.Stop()
			continue
		}

	loop:
		for {
			select {
			case err := <-doneChan:
				log.Printf("handleDirectorMessages ended: %v. Reconnecting...", err)
				break loop

			case <-ticker.C:
				err := client.send(&pb.NodeMessage{
					NodeId:    nodeID,
					Heartbeat: true,
					Status:    enum.StillAlive.Int(),
				})
				if err != nil {
					log.Printf("Heartbeat send error: %v. Reconnecting...", err)
					break loop
				}
			}
		}

		cancel()
		client.close()
		ticker.Stop()

		log.Println("Stream disconnected, reconnecting in 5s...")
		time.Sleep(5 * time.Second)
	}
}

// handleDirectorMessages reads from the Director stream.
func handleDirectorMessages(client *NodeClient) error {
	for {
		msg, err := client.stream.Recv()
		if err == io.EOF {
			log.Println("[Node] Director closed stream.")
			return nil
		}
		if err != nil {
			return fmt.Errorf("stream recv error: %w", err)
		}
		log.Printf("[Node] Received command=%s, job_id=%s, msg=%s\n",
			msg.GetCommand(), msg.GetJobId(), msg.GetMessage())

		switch msg.GetCommand() {
		case enum.Generate.String():
			jobID := msg.GetJobId()
			workflow := msg.GetPromptJson()
			log.Printf("[Node] Doing generation for job %s with workflow len=%d\n", jobID, len(workflow))
			go func(workflow []byte, jobID string) {
				promptID, err := comfyui.CallComfyUI(workflow)
				if err != nil {
					fmt.Println("[Node] comfyui.CallComfyUI error:", err)
					return
				}

				if client.mapHistory == nil {
					client.mapHistory = make(map[string]string)
				}

				client.mu.Lock()
				client.mapHistory[jobID] = promptID
				client.mu.Unlock()
			}(workflow, jobID)
			nodeName, err := config.LoadField(config.NodeName)
			if err != nil {
				return fmt.Errorf("failed to load node name: %w", err)
			}
			errSend := client.send(&pb.NodeMessage{
				NodeId: nodeName,
				Status: enum.CommandSuccess.Int(),
				Result: []byte(""),
			})
			if errSend != nil {
				return fmt.Errorf("failed to send result: %w", errSend)
			}
		case enum.Ping.String():
			log.Println("[Node] Received pong from director.")
		default:
			log.Println("[Node] Unknown command.")
		}
	}
}

func checkHistory(client *NodeClient) {
	var toRemove []string

	// Collect history info without performing IO while holding the lock.
	client.mu.Lock()
	localHistory := make(map[string]string)
	for jobID, promptID := range client.mapHistory {
		localHistory[jobID] = promptID
	}
	client.mu.Unlock()

	for jobID, promptID := range localHistory {
		historyResp, err := http.Get("http://localhost:8188/history")
		if err != nil {
			fmt.Println("Failed to get history:", err)
			continue
		}
		historyBody, _ := io.ReadAll(historyResp.Body)
		historyResp.Body.Close()

		var history model.HistoryResponse
		if err := json.Unmarshal(historyBody, &history); err != nil {
			fmt.Println("Failed to unmarshal history:", err)
			continue
		}

		entry, exists := history[promptID]
		if !exists {
			fmt.Println("Prompt ID not found yet, retrying...")
			continue
		}

		if entry.Status.Completed {
			fmt.Println("Generation completed successfully!")

			nodeName, err := config.LoadField(config.NodeName)
			if err != nil {
				fmt.Println("failed to load node name:", err)
				continue
			}

			// Process outputs without holding the lock.
			for _, output := range entry.Outputs {
				if len(output.Images) > 0 {
					for i, imgFile := range output.Images {
						filePath := filepath.Join("./comfyui/output", imgFile.Filename)
						fileBytes, err := os.ReadFile(filePath)
						if err != nil {
							fmt.Println("Failed to read output file:", err)
							continue
						}
						jpg, err := utils.ConvertPngToJpg(fileBytes, 85)
						if err != nil {
							fmt.Println("Failed to convert output file:", err)
							continue
						}

						sendFunc := func() error {
							return client.send(&pb.NodeMessage{
								NodeId:        nodeName,
								Status:        enum.DoneGenerating.Int(),
								Result:        jpg,
								JobId:         jobID,
								TotalPictures: int32(len(output.Images)),
								PictureIndex:  int32(i),
							})
						}

						err = utils.RetrySend(sendFunc, 3, 3*time.Second)

						if err != nil {
							fmt.Println("Failed to send image to node:", err)
							continue
						}

						// Remove the file after sending
						if err = os.Remove(filePath); err != nil {
							fmt.Println("Failed to remove image file:", err)
						}
					}
				} else {
					fmt.Println("Generation completed, but no images found")
				}
			}
			// Mark jobID for removal from the history.
			toRemove = append(toRemove, jobID)
		} else {
			fmt.Println("Generation still ongoing, waiting...")
		}
	}

	// Remove processed jobIDs from the client's history map.
	if len(toRemove) > 0 {
		client.mu.Lock()
		for _, jobID := range toRemove {
			delete(client.mapHistory, jobID)
		}
		client.mu.Unlock()
	}
}

func checkHistoryPeriodically(ctx context.Context, client *NodeClient, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("[checkHistoryPeriodically] Stopping due to context cancellation.")
			return
		case <-ticker.C:
			checkHistory(client)
		}
	}
}
