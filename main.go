package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"log/slog"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func main() {
	ctx := context.Background()
	endpoint := "localhost:8333" // SeaweedFS S3 endpoint
	accessKey := "admin"
	secretKey := "admin123456"
	bucketName := "my-bucket"

	txtFilename := "hello.txt"
	txtFilepath := filepath.Join("data", txtFilename)
	txtObjectName := filepath.Join("admin", txtFilename)

	pngFilename := "seaweedfs.png"
	pngFilepath := filepath.Join("data", pngFilename)
	pngObjectName := filepath.Join("admin", pngFilename)

	logger := slog.Default().
		With(
			"endpoint", endpoint,
			"bucket", bucketName,
		)

	// Create MinIO client
	logger.Info("Connecting to SeaweedFS S3")
	client, err := minio.New(endpoint, &minio.Options{
		Creds: credentials.NewStaticV4(
			accessKey, secretKey, "",
		),
		Secure: false,
	})
	if err != nil {
		logger.Error(
			"Failed to create MinIO client",
			"error", err,
		)
		return
	}
	logger.Info("Successfully connected to SeaweedFS S3")

	// Check if bucket exists, create if not
	logger.Info("Checking if bucket exists")
	exist, err := client.BucketExists(ctx, bucketName)
	if err != nil {
		logger.Error(
			"Failed to check if bucket exists",
			"error", err,
		)
		return
	}
	if !exist {
		logger.Info("Bucket does not exist, creating bucket")
		err := client.MakeBucket(ctx, bucketName, minio.MakeBucketOptions{Region: "us-east-1"})
		if err != nil {
			logger.Error(
				"Failed to create bucket",
				"error", err,
			)
			return
		}
		logger.Info("Bucket created")
	}

	// Upload a text file

	logger.Info(
		"Uploading object",
		"object", txtObjectName,
	)
	_, err = client.FPutObject(
		ctx,
		bucketName,
		txtObjectName,
		txtFilepath,
		minio.PutObjectOptions{ContentType: "text/plain"},
	)
	if err != nil {
		logger.Error(
			"Failed to upload object",
			"object", txtObjectName,
			"error", err,
		)
		return
	}
	logger.Info(
		"Object uploaded successfully",
		"object", txtObjectName,
	)

	// Generate presigned URL and download the file
	logger.Info(
		"Generating presigned URL for object",
		"object", txtObjectName,
	)
	url, err := client.PresignedGetObject(
		ctx,
		bucketName,
		txtObjectName,
		time.Minute,
		nil,
	)
	if err != nil {
		logger.Error(
			"Failed to generate presigned URL",
			"object", txtObjectName,
			"error", err,
		)
		return
	}
	logger.Info(
		"Downloading object using presigned URL",
		"object", txtObjectName,
	)
	_, err = downloadObject(ctx, url.String())
	if err != nil {
		logger.Error(
			"Failed to download object",
			"object", txtObjectName,
			"error", err,
		)
		return
	}

	// Remove the uploaded object
	logger.Info(
		"Removing object",
		"object", txtObjectName,
	)
	err = client.RemoveObject(
		ctx,
		bucketName,
		txtObjectName,
		minio.RemoveObjectOptions{},
	)
	if err != nil {
		logger.Error(
			"Failed to remove object",
			"object", txtObjectName,
			"error", err,
		)
		return
	}
	logger.Info(
		"Object removed successfully",
		"object", txtObjectName,
	)

	// Check object stats after removed
	logger.Info(
		"Check object stats after removed",
		"object", txtObjectName,
	)
	_, err = client.StatObject(
		ctx,
		bucketName,
		txtObjectName,
		minio.StatObjectOptions{},
	)
	if err != nil {
		if minio.ToErrorResponse(err).Code != "NoSuchKey" {
			logger.Error(
				"Failed to stat object",
				"object", txtObjectName,
				"error", err,
			)
			return
		}
		logger.Info(
			"Object has been removed as expected",
			"object", txtObjectName,
		)
	}

	// Upload a PNG file using presigned URL
	logger.Info(
		"Uploading PNG object using presigned URL",
		"object", pngObjectName,
	)
	uploadPresignedURL, err := client.PresignedPutObject(
		ctx,
		bucketName,
		pngObjectName,
		time.Minute,
	)
	if err != nil {
		logger.Error(
			"Failed to generate presigned PUT URL",
			"object", pngObjectName,
			"error", err,
		)
		return
	}
	err = uploadObject(ctx, uploadPresignedURL.String(), pngFilepath)
	if err != nil {
		logger.Error(
			"Failed to upload object using presigned URL",
			"object", pngObjectName,
			"error", err,
		)
		return
	}
	pngObjectInfo, err := client.StatObject(
		ctx,
		bucketName,
		pngObjectName,
		minio.StatObjectOptions{},
	)
	if err != nil {
		logger.Error(
			"Failed to stat uploaded PNG object",
			"object", pngObjectName,
			"error", err,
		)
		return
	}
	logger.Info(
		"PNG object uploaded successfully",
		"object", pngObjectName,
		"size", pngObjectInfo.Size,
	)

	// Remove the uploaded PNG object
	logger.Info(
		"Removing PNG object",
		"object", pngObjectName,
	)
	err = client.RemoveObject(
		ctx,
		bucketName,
		pngObjectName,
		minio.RemoveObjectOptions{},
	)
	if err != nil {
		logger.Error(
			"Failed to remove PNG object",
			"object", pngObjectName,
			"error", err,
		)
		return
	}
	logger.Info(
		"PNG object removed successfully",
		"object", pngObjectName,
	)
}

func uploadObject(ctx context.Context, url string, filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	httpClient := &http.Client{}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, file)
	if err != nil {
		return err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to upload object, status code: %d", resp.StatusCode)
	}

	return nil
}

func downloadObject(ctx context.Context, url string) ([]byte, error) {
	httpClient := &http.Client{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to download object, status code: %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return data, nil
}
