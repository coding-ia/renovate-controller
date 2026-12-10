package store

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func GetS3Object(ctx context.Context, bucketName string, key string) (string, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return "", fmt.Errorf("unable to load SDK config, %w", err)
	}

	s3Client := s3.NewFromConfig(cfg)

	getObjectOutput, err := s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return "", fmt.Errorf("failed to get object from S3, %w", err)
	}
	defer getObjectOutput.Body.Close()

	buf := new(bytes.Buffer)
	_, err = io.Copy(buf, getObjectOutput.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read object data, %w", err)
	}

	return buf.String(), nil
}
