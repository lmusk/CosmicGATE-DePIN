package utils

import (
	"bytes"
	"context"
	"fmt"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"os"
	"path/filepath"
)

func BytesToFileAndUploadS3(imageBytes []byte, filename, bucket string) error {
	tmpFilePath := filepath.Join("./output_images", filename)
	f, err := os.Create(tmpFilePath)
	if err != nil {
		return fmt.Errorf("error creating file %s: %w", tmpFilePath, err)
	}
	defer func(f *os.File) {
		err := f.Close()
		if err != nil {
			fmt.Println("error closing file", err)
			return
		}
	}(f)

	if _, err = f.Write(imageBytes); err != nil {
		return fmt.Errorf("error writing to file %s: %w", tmpFilePath, err)
	}
	fmt.Println("Temporary file created:", tmpFilePath)

	ctx := context.Background()
	cfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(os.Getenv("AWS_TOKEN"), os.Getenv("AWS_SECRET"), ""),
		),
	)

	if err != nil {
		return err
	}

	svc := s3.NewFromConfig(cfg)

	key := "generated_images/" + filename

	input := &s3.PutObjectInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(imageBytes),
		ContentType: aws.String("image/jpeg"),
	}

	_, err = svc.PutObject(ctx, input)
	if err != nil {
		return fmt.Errorf("error uploading file to S3: %w", err)
	}

	return nil
}
