package grpcServer

import (
	"fmt"
	"github.com/goccy/go-json"
	"io"
	"log"
	"math/rand"
	"p2pGenerate/db"
	"p2pGenerate/enum"
	pb "p2pGenerate/grpcModels"
	"p2pGenerate/model"
	"p2pGenerate/utils"
	"sync"
	"time"
)

type nodeStream struct {
	pb.DirectorService_NodeStreamServer
	done chan struct{} // closed when the stream's Context is cancelled
}

// DirectorServer implements DirectorServiceServer
type DirectorServer struct {
	pb.UnimplementedDirectorServiceServer
	mu        sync.Mutex
	nodeConns map[string]*nodeStream
	watchdog  *JobWatchdog
}

func NewDirectorServer() *DirectorServer {
	d := &DirectorServer{nodeConns: make(map[string]*nodeStream)}
	d.watchdog = NewJobWatchdog(d, 15*time.Minute, 2)
	go d.watchdog.Run()

	return d
}

func (d *DirectorServer) registerNode(id string, ns *nodeStream) {
	d.mu.Lock()
	d.nodeConns[id] = ns
	d.mu.Unlock()
	log.Printf("[Director] Registered stream for node %s", id)
}

func (d *DirectorServer) unregisterNode(id string) {
	d.mu.Lock()
	delete(d.nodeConns, id)
	d.mu.Unlock()
	log.Printf("[Director] Unregistered stream for node %s", id)
}

// NodeStream is a bidirectional stream. The Node connects, sends NodeMessages;
// The Director can also send DirectorMessages back.
func (d *DirectorServer) NodeStream(stream pb.DirectorService_NodeStreamServer) error {
	ns := &nodeStream{stream, make(chan struct{})}

	// fire when peer (node) closes transport
	go func() {
		<-stream.Context().Done()
		close(ns.done)
	}()

	var nodeID string

	defer func() {
		if nodeID != "" {
			_, _ = db.InsertSQL("UPDATE nodes SET available=false, busy=false WHERE name=$1", nodeID)
			d.unregisterNode(nodeID)
		}
	}()

	for {
		msg, err := stream.Recv()
		if err == io.EOF {
			log.Printf("[Director] Node %s closed stream.", nodeID)

			return nil
		}
		if err != nil {
			log.Printf("[Director] Recv error from node %s: %v", nodeID, err)

			return err
		}

		/* first message → learn node ID and mark available */
		if nodeID == "" {
			nodeID = msg.GetNodeId()
			if _, err := db.InsertSQL("UPDATE nodes SET available=true WHERE name=$1", nodeID); err != nil {
				return err
			}
			d.registerNode(nodeID, ns)
		}

		log.Printf("[Director] From node=%s status=%s heartbeat=%v",
			nodeID, enum.StatusFromInt(msg.GetStatus()), msg.GetHeartbeat())

		if msg.GetStatus() == enum.DoneGenerating.Int() {
			image := msg.GetResult()
			indexImage := msg.GetPictureIndex()
			totalImages := msg.GetTotalPictures()
			jobID := msg.GetJobId()

			_, err := db.InsertSQL("UPDATE nodes SET busy = false WHERE name = $1", nodeID)
			if err != nil {
				log.Printf("[Director] Failed to update job status to done: %v", err)

				continue
			}

			timestamp := time.Now().Format("20060102-150405")
			filename := fmt.Sprintf("%s__%d_of_%d.jpg", timestamp, indexImage+1, totalImages)

			err = utils.BytesToFileAndUploadS3(image, filename, "imagesbucketcosmicai")
			if err != nil {
				log.Println(err.Error())

				continue
			}

			link := "https://imagesbucketcosmicai.s3.us-east-1.amazonaws.com/generated_images/" + filename

			log.Printf("[Director] Successfully saved image %d/%d from job %s to %s",
				indexImage+1, totalImages, jobID, link)

			_, err = db.InsertSQL("INSERT INTO images_p2p (job_uuid, index_image,location) VALUES ($1, $2, $3)", jobID, indexImage, link)
			if err != nil {
				log.Printf("[Director] Failed to insert image into database: %v", err)

				continue
			}

			countImagesForJob := db.ReadValueEmpty[int32]("SELECT COUNT(id) FROM images_p2p WHERE job_uuid = $1", jobID)

			if countImagesForJob == totalImages {
				_, err = db.InsertSQL("UPDATE jobs SET done = true, time_finish = NOW() WHERE uuid = $1", jobID)
				if err != nil {
					log.Printf("[Director] Failed to update job status to done: %v", err)

					continue
				}
				go d.watchdog.RemoveJob(jobID)
			}
		}

		if msg.GetHeartbeat() {
			status := msg.GetStatus()
			log.Printf("[Director] Node %s heartbeat received", nodeID)

			if status == enum.Busy.Int() {
				fmt.Printf("Node %s is busy \n", nodeID)
				_, _ = db.InsertSQL("UPDATE nodes SET busy = true WHERE name = $1", nodeID)
			} else if status == enum.StillAlive.Int() {
				fmt.Printf("Node %s is still alive \n", nodeID)
				_, _ = db.InsertSQL("UPDATE nodes SET busy = false WHERE name = $1", nodeID)
			}

			resp := &pb.DirectorMessage{
				Command: enum.Ping.String(),
				Message: "Acknowledged your heartbeat",
			}
			if err := stream.Send(resp); err != nil {
				log.Printf("[Director] Send error to node %s: %v", nodeID, err)

				return err
			}
		}
	}
}

func (d *DirectorServer) sendOrDrop(nodeID string, msg *pb.DirectorMessage) error {
	d.mu.Lock()
	ns, ok := d.nodeConns[nodeID]
	d.mu.Unlock()
	if !ok {
		return fmt.Errorf("node %s not connected", nodeID)
	}

	select {
	case <-ns.done:
		d.unregisterNode(nodeID)

		return fmt.Errorf("node %s stream closed", nodeID)
	default:
	}

	if err := ns.Send(msg); err != nil {
		log.Printf("[Director] Send failed to node %s: %v", nodeID, err)
		d.unregisterNode(nodeID)

		return err
	}

	return nil
}

// PushGenerateCommand sends a "generate" command to the specified node.
func (d *DirectorServer) PushGenerateCommand(nodeID, jobID string, prompt model.WAGenerateImageReq) error {
	rand.NewSource(time.Now().UnixNano())
	seed := rand.Intn(1e10)

	baseHeight := 1024
	height, width, err := utils.ModifyAspectRatio(baseHeight, prompt.AspectRatio)
	if err != nil {
		return fmt.Errorf("failed to modify aspect ratio: %w", err)
	}

	req := model.DirectorPromptRequest{
		PositivePrompt: prompt.Prompt,
		PromptFile:     prompt.PromptFile,
		ImageInput:     prompt.ImageInput,
		NegativePrompt: prompt.NegativePrompt,
		NumberOfImages: prompt.NumberOfImages,
		Width:          width,
		Height:         height,
		Seed:           seed,
		Steps:          20,
		Denoise:        1,
		CFG:            1,
		SamplerName:    "euler",
		TensorFileName: "",
	}

	promptGen, err := json.Marshal(req)
	if err != nil {
		log.Printf("[Director] Failed to generate prompt: %v", err)

		return fmt.Errorf("failed to generate prompt: %w", err)
	}

	msg := &pb.DirectorMessage{
		Command:    enum.Generate.String(),
		JobId:      jobID,
		PromptJson: promptGen,
		Message:    "Start generating",
	}

	if err := d.sendOrDrop(nodeID, msg); err != nil {
		return fmt.Errorf("push generate: %w", err)
	}

	d.watchdog.AddJob(jobID, nodeID, prompt)

	log.Printf("[Director] Pushed generate command to node=%s for job=%s\n", nodeID, jobID)

	return nil
}
