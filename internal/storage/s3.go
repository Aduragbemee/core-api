package storage

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Aduragbemee/core-api/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
)

type PresignedUpload struct {
	UploadURL  string `json:"upload_url"`
	PublicURL  string `json:"public_url"`
	StorageKey string `json:"storage_key"`
	ExpiresIn  int    `json:"expires_in_seconds"`
}

type S3Client struct {
	client        *s3.Client
	presigner     *s3.PresignClient
	bucket        string
	publicBaseURL string
}

func NewS3Client(ctx context.Context, cfg *config.Config) (*S3Client, error) {
	if cfg.S3AccessKeyID == "" || cfg.S3SecretAccessKey == "" {
		return nil, nil // S3 disabled when credentials are not configured
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(
		ctx,
		awsconfig.WithRegion(cfg.S3Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.S3AccessKeyID, cfg.S3SecretAccessKey, ""),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.S3Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.S3Endpoint)
		}
		o.UsePathStyle = cfg.S3UsePathStyle
	})

	return &S3Client{
		client:        client,
		presigner:     s3.NewPresignClient(client),
		bucket:        cfg.S3Bucket,
		publicBaseURL: strings.TrimRight(cfg.S3PublicBaseURL, "/"),
	}, nil
}

func (s *S3Client) PresignPutObject(ctx context.Context, folder, filename, contentType string, ttl time.Duration) (*PresignedUpload, error) {
	if s == nil {
		return nil, fmt.Errorf("object storage is not configured")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	cleanFolder := strings.Trim(folder, "/")
	if cleanFolder == "" {
		cleanFolder = "uploads"
	}
	key := fmt.Sprintf("%s/%s%s", cleanFolder, uuid.NewString(), ext)

	req, err := s.presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return nil, fmt.Errorf("presign put object: %w", err)
	}

	publicURL := key
	if s.publicBaseURL != "" {
		publicURL = fmt.Sprintf("%s/%s", s.publicBaseURL, key)
	}

	return &PresignedUpload{
		UploadURL:  req.URL,
		PublicURL:  publicURL,
		StorageKey: key,
		ExpiresIn:  int(ttl.Seconds()),
	}, nil
}

func (s *S3Client) DeleteObject(ctx context.Context, key string) error {
	if s == nil || key == "" {
		return nil
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	return err
}
