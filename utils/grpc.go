package utils

import (
	"log"
	"time"
)

// RetrySend tries to send your message multiple times with delay between attempts
func RetrySend(sendFunc func() error, maxRetries int, delay time.Duration) error {
	var err error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		err = sendFunc()
		if err == nil {
			return nil
		}

		log.Printf("[RetrySend] Attempt %d failed: %v. Retrying in %v...\n", attempt, err, delay)
		time.Sleep(delay)
	}

	return err
}
