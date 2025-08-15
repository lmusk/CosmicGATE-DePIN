package grpcServer

import (
	"log"
	"p2pGenerate/db"
	"p2pGenerate/model"
	"sync"
	"time"
)

type JobWatchdog struct {
	activeJobs sync.Map
	director   *DirectorServer
	timeout    time.Duration
	maxRetries int
}

type watchedJob struct {
	JobID      string
	NodeID     string
	Prompt     model.WAGenerateImageReq
	StartedAt  time.Time
	RetryCount int
}

func NewJobWatchdog(director *DirectorServer, timeout time.Duration, maxRetries int) *JobWatchdog {
	jd := &JobWatchdog{
		director:   director,
		activeJobs: sync.Map{},
		timeout:    timeout,
		maxRetries: maxRetries,
	}
	return jd
}

func (j *JobWatchdog) Run() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		j.activeJobs.Range(func(key, value any) bool {
			jobID := key.(string)
			job := value.(*watchedJob)
			if time.Since(job.StartedAt) > j.timeout {
				log.Printf("[Watchdog] Job %s timed out on node %s", jobID, job.NodeID)
				if job.RetryCount >= j.maxRetries {
					log.Printf("[Watchdog] Job %s exceeded max retries", jobID)
					j.activeJobs.Delete(jobID)

					return true
				}

				modelID, err := db.ReadValue[int64]("SELECT id FROM models WHERE workflow_json = $1 LIMIT 1", job.Prompt.PromptFile)
				if err != nil {
					log.Printf("[Watchdog] Failed to get model ID for job %s: %v", jobID, err)
					j.activeJobs.Delete(jobID)

					return true
				}

				availableNode := db.ReadValueEmpty[string]("SELECT name FROM nodes WHERE available = true AND busy = false AND name != $1 AND model_id = $2  LIMIT 1", job.NodeID, modelID)
				if availableNode == "" {
					log.Printf("[Watchdog] No available nodes to retry job %s", jobID)

					return true
				}

				log.Printf("[Watchdog] Retrying job %s on node %s", jobID, availableNode)
				err = j.director.PushGenerateCommand(availableNode, job.JobID, job.Prompt)
				if err != nil {
					log.Printf("[Watchdog] Failed to re-queue job %s: %v", jobID, err)

					return true
				}
				job.NodeID = availableNode
				job.StartedAt = time.Now()
				job.RetryCount++
			}

			return true

		})
	}
}

func (j *JobWatchdog) AddJob(jobID, nodeID string, prompt model.WAGenerateImageReq) {
	j.activeJobs.Store(jobID, &watchedJob{
		JobID:     jobID,
		NodeID:    nodeID,
		Prompt:    prompt,
		StartedAt: time.Now(),
	})
	log.Printf("[Watchdog] Tracking job %s on node %s", jobID, nodeID)
}

func (j *JobWatchdog) RemoveJob(jobID string) {
	j.activeJobs.Range(func(key, value any) bool {
		if key.(string) == jobID {
			j.activeJobs.Delete(key)
			log.Printf("[Watchdog] Job %s removed from tracking", jobID)

			return false
		}

		return true
	})
}
